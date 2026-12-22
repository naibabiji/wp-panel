package executor

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/naibabiji/wp-panel/config"
	"github.com/naibabiji/wp-panel/database"
)

type ProxyDraft struct {
	proxyDomains
	Note    string      `json:"note"`
	Expires string      `json:"expires_at"`
	Config  ProxyConfig `json:"config"`
}

type ProxySite struct {
	LogSiteID int `json:"log_site_id"`
	ProxyDraft
	ID         string     `json:"id"`
	State      string     `json:"state"`
	Revision   int64      `json:"revision"`
	PublicURLs []string   `json:"public_urls"`
	Source     string     `json:"ssl_source"`
	Expiry     *time.Time `json:"ssl_expiry"`
	LastError  string     `json:"ssl_error"`
	Cert       string     `json:"-"`
}

func (d *ProxyDraft) Normalize() error {
	var err error
	d.proxyDomains, err = normalizeProxyDomains(d.proxyDomains)
	if err != nil {
		return err
	}
	if utf8.RuneCountInString(d.Note) > 255 {
		return errors.New("备注过长")
	}
	if d.Expires != "" {
		if _, err := time.Parse(time.DateOnly, d.Expires); err != nil {
			return errors.New("到期时间无效")
		}
	}
	return d.Config.normalize()
}

func proxyQuery(id string) ([]ProxySite, error) {
	rows, err := database.GetDB().Query(`SELECT s.id,(SELECT scope FROM diagnostic_sites WHERE proxy_id=s.id),s.note,coalesce(date(s.expires_at),''),s.state,s.revision,s.config_json,
 s.ssl_source,s.ssl_expiry,s.ssl_error,s.cert_directory,p.name,
 (SELECT json_group_array(name) FROM (SELECT name FROM proxy_names WHERE site_id=s.id AND role='alias' ORDER BY name))
 FROM proxy_sites s JOIN proxy_names p ON s.id=p.site_id AND p.role='primary'
 WHERE (?='' OR s.id=?) ORDER BY s.created_at DESC,s.id`, id, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []ProxySite{}
	for rows.Next() {
		var s ProxySite
		var config, aliases []byte
		if err := rows.Scan(&s.ID, &s.LogSiteID, &s.Note, &s.Expires, &s.State, &s.Revision, &config, &s.Source, &s.Expiry, &s.LastError, &s.Cert, &s.Primary, &aliases); err != nil {
			return nil, err
		}
		if err := errors.Join(json.Unmarshal(config, &s.Config), json.Unmarshal(aliases, &s.Aliases)); err != nil {
			return nil, err
		}
		if s.Config.LogMode == "" {
			s.Config.LogMode = "basic"
		}
		if s.Config.LogRetentionDays == 0 {
			s.Config.LogRetentionDays = defaultProxyRetention
		}
		s.PublicURLs, _ = s.publicAddresses()
		result = append(result, s)
	}
	return result, rows.Err()
}

func ListProxySites() ([]ProxySite, error) { return proxyQuery("") }

// Group by port conservatively: IPv4 and IPv6 may terminate at one process.
func RelatedProxyDomains(sites []ProxySite, c ProxyConfig, exclude string) []string {
	ports := map[string]bool{}
	for _, r := range c.Routes {
		if u, e := url.Parse(r.Upstream.URL); e == nil {
			ports[u.Port()] = true
		}
	}
	found := []string{}
	for _, s := range sites {
		if s.ID == exclude {
			continue
		}
		for _, r := range s.Config.Routes {
			if u, e := url.Parse(r.Upstream.URL); e == nil && ports[u.Port()] {
				found = append(found, s.names()...)
				break
			}
		}
	}
	return found
}

func GetProxySite(id string) (ProxySite, error) {
	if id == "" {
		return ProxySite{}, sql.ErrNoRows
	}
	rows, err := proxyQuery(id)
	if err != nil {
		return ProxySite{}, err
	}
	if len(rows) != 1 {
		return ProxySite{}, sql.ErrNoRows
	}
	return rows[0], nil
}

func proxyReservedPorts() (map[string]bool, error) {
	ports := map[string]bool{}
	if database.GetDB() == nil {
		return nil, errors.New("database unavailable")
	}
	sites, err := ListProxySites()
	if err != nil {
		return nil, err
	}
	for _, s := range sites {
		for _, r := range s.Config.Routes {
			u, err := url.Parse(r.Upstream.URL)
			if err != nil {
				return nil, err
			}
			ports[u.Port()] = true
		}
	}
	return ports, nil
}

func (s *ProxySite) save(ctx context.Context, tx *sql.Tx) error {
	config, err := json.Marshal(s.Config)
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `UPDATE proxy_sites SET note=?,expires_at=NULLIF(?,''),state=?,revision=revision+1,config_json=?,previous_routes_json='[]',ssl_source=?,ssl_expiry=?,ssl_error=?,cert_directory=?,updated_at=CURRENT_TIMESTAMP WHERE id=? AND revision=?`,
		s.Note, s.Expires, s.State, string(config), s.Source, s.Expiry, s.LastError, s.Cert, s.ID, s.Revision)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return errors.New("入口已变更，请刷新")
	}
	return s.proxyDomains.replace(ctx, tx, s.ID)
}

type ProxyChange struct {
	ID          string     `json:"-"`
	Action      string     `json:"action"`
	Revision    int64      `json:"revision"`
	Draft       ProxyDraft `json:"draft"`
	Certificate string     `json:"certificate"`
	Key         string     `json:"key"`
}

func executeProxyChange(p *ProxyChange) TaskResult {
	defer func() { p.Certificate = ""; p.Key = "" }()
	s, err := applyProxyChange(p)
	if err != nil {
		return TaskResult{Message: err.Error(), ErrorCode: "proxy_change_failed"}
	}
	return TaskResult{Success: true, Message: "反代入口已更新", Data: s}
}

func applyProxyChange(p *ProxyChange) (ProxySite, error) {
	ctx := context.Background()
	var s ProxySite
	if err := validateProxyPaths(); err != nil {
		return s, err
	}
	gate, err := acquireMaintenanceLifecycleFile(config.AppConfig)
	if err != nil {
		return s, errors.New("面板维护中，请稍后重试")
	}
	defer gate.Close()
	if p.Action == "create" || p.Action == "edit" {
		if _, err = resolveProxyCDN(p.Draft.Config.CDNGroupIDs, true); err != nil {
			return s, err
		}
	}
	if p.Action == "create" {
		if err = p.Draft.Normalize(); err != nil {
			return s, err
		}
		raw, marshalErr := json.Marshal(p.Draft.Config)
		if marshalErr != nil {
			return s, marshalErr
		}
		GlobalAdminer.mu.Lock()
		err = p.Draft.Config.checkAdminerLocked()
		if err == nil {
			p.ID, err = reserveProxySite(ctx, p.Draft.proxyDomains, string(raw))
		}
		GlobalAdminer.mu.Unlock()
		if err != nil {
			return s, err
		}
		p.Revision = 1
		// A failed first publish may have provisioned only a temporary reservation.
		// If the file still exists, keep its ownership for recovery.
		defer func() {
			if _, e := os.Lstat((ProxySite{ID: p.ID}).confPath()); os.IsNotExist(e) {
				_, e = database.GetDB().Exec("DELETE FROM proxy_sites WHERE id=? AND revision=1 AND state='paused'", p.ID)
				logRecoveryFailure("清理反代入口预留", e)
			}
		}()
	}
	lock, err := lockProxySite(p.ID)
	if err != nil {
		return s, err
	}
	defer lock.Close()
	s, err = GetProxySite(p.ID)
	if err != nil {
		return s, err
	}
	if s.Revision != p.Revision {
		return s, errors.New("入口已变更，请刷新")
	}
	if s.State == "deleting" && p.Action != "delete" {
		return s, errors.New("入口正在删除")
	}
	prev := s
	switch p.Action {
	case "create", "edit":
		if err = p.Draft.Normalize(); err != nil {
			return s, err
		}
		if p.Action == "edit" && s.Config.HTTPS != p.Draft.Config.HTTPS {
			return s, errors.New("请单独修改证书设置")
		}
		if p.Draft.Config.LogMode == "" {
			p.Draft.Config.LogMode = prev.Config.LogMode
		}
		if p.Draft.Config.LogRetentionDays == 0 {
			p.Draft.Config.LogRetentionDays = prev.Config.LogRetentionDays
		}
		s.ProxyDraft = p.Draft
		if p.Action == "create" {
			s.State = "active"
		}
	case "logs":
		// Only copy logging fields onto the locked revision. A disabled CDN
		// group can remain referenced without authorizing a new selection.
		if p.Draft.Config.LogMode == "" || p.Draft.Config.LogRetentionDays < 1 {
			return s, errors.New("缺少日志设置")
		}
		s.Config.ErrorLog = p.Draft.Config.ErrorLog
		s.Config.LogMode = p.Draft.Config.LogMode
		s.Config.LogRetentionDays = p.Draft.Config.LogRetentionDays
	case "pause":
		s.State = "paused"
	case "enable":
		s.State = "active"
	case "delete":
		s.State = "deleting"
	case "remove":
		s.Config.HTTPS = s.Config.Requirements.HTTPS
		s.Cert = ""
		s.Source = ""
		s.Expiry = nil
		s.LastError = ""
	case "auto", "manual":
		s.Config.HTTPS = true
	default:
		return s, errors.New("无效操作")
	}
	if p.Action != "delete" && p.Action != "pause" {
		if err = s.Normalize(); err != nil {
			return s, err
		}
	}
	release, err := lockDomainNames(append(prev.names(), s.names()...)...)
	if err != nil {
		return s, err
	}
	defer release()
	changedNames := strings.Join(prev.names(), " ") != strings.Join(s.names(), " ")
	if changedNames {
		for _, name := range s.names() {
			if !slices.Contains(prev.names(), name) {
				if err = checkCreateSiteDomainAndMigration(ctx, name, nil); err != nil {
					return s, err
				}
			}
		}
	}
	if p.Action == "delete" || p.Action == "edit" {
		if a, e := currentApproval(s.ID); e == nil && a != "" {
			defer forgetDetachedGrant(s.ID, a)
		}
	}
	return publishProxyChange(ctx, prev, s, p, changedNames)
}

func renewProxySites(threshold time.Time) (renewed, failed []string) {
	sites, err := ListProxySites()
	if err != nil {
		return nil, []string{"读取反代入口失败"}
	}
	for _, s := range sites {
		if s.State != "active" || s.Source != "auto" || s.Expiry == nil || s.Expiry.After(threshold) {
			continue
		}
		_, err = applyProxyChange(&ProxyChange{ID: s.ID, Revision: s.Revision, Action: "auto"})
		if err != nil {
			failed = append(failed, fmt.Sprintf("%s(反代续签失败)", s.Primary))
			_, _ = database.GetDB().Exec("UPDATE proxy_sites SET ssl_error='续签失败' WHERE id=? AND revision=?", s.ID, s.Revision)
		} else {
			renewed = append(renewed, s.Primary)
		}
	}
	return
}
