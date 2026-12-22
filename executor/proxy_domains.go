package executor

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/google/uuid"
	"github.com/naibabiji/wp-panel/database"
)

// Reservations must survive pre-publication work (e.g. ACME) but never
// serialize unrelated domains or hold a SQLite transaction across I/O.
// All acquisitions are nonblocking. A partial acquisition is unwound on error.
func lockDomainNames(names ...string) (func(), error) {
	files := map[string]*os.File{}
	release := func() {
		for _, f := range files {
			_ = f.Close()
		}
	}
	for _, raw := range names {
		name := strings.ToLower(strings.TrimSpace(raw))
		if name == "" || files[name] != nil {
			continue
		}
		path, err := operationLockPath(fmt.Sprintf("domain-%x.lock", sha256.Sum256([]byte(name))))
		if err != nil {
			release()
			return nil, errors.New("域名锁目录不可用")
		}
		f, ok := tryOperationFileLock(path)
		if !ok {
			release()
			return nil, errors.New("域名正在配置，请稍后重试")
		}
		files[name] = f
	}
	return release, nil
}

func lockProxySite(id string) (*os.File, error) {
	key, ok := strings.CutPrefix(id, "proxy-")
	u, err := uuid.Parse(key)
	if !ok || err != nil || u.String() != key {
		return nil, errors.New("反代网站标识无效")
	}
	path, err := operationLockPath("proxy-site-" + key + ".lock")
	if err != nil {
		return nil, err
	}
	f, ok := tryOperationFileLock(path)
	if !ok {
		return nil, errors.New("反代网站正在配置，请稍后重试")
	}
	return f, nil
}

type proxyDomains struct {
	Primary string   `json:"domain"`
	Aliases []string `json:"aliases"`
}

func normalizeProxyDomains(d proxyDomains) (proxyDomains, error) {
	d.Primary = strings.ToLower(strings.TrimSpace(d.Primary))
	if !IsValidDomain(d.Primary) {
		return proxyDomains{}, errors.New("反代主域名格式不合法")
	}
	var err error
	d.Aliases, err = normalizeSiteProvisioningAliases(d.Aliases, d.Primary)
	return d, err
}

func (d proxyDomains) names() []string { return append([]string{d.Primary}, d.Aliases...) }

// Call inside the same transaction as the site revision change. The SQLite
// guards also cover migration reservations made after a successful preview.
func (d proxyDomains) replace(ctx context.Context, tx *sql.Tx, id string) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM proxy_names WHERE site_id=?", id); err != nil {
		return err
	}
	for i, name := range d.names() {
		role := "alias"
		if i == 0 {
			role = "primary"
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO proxy_names(name,site_id,role) VALUES(?,?,?)", name, id, role); err != nil {
			if strings.Contains(err.Error(), "domain_conflict") || strings.Contains(err.Error(), "UNIQUE constraint failed: proxy_names.name") {
				return siteProvisioningError("domain_conflict", "域名或别名已被占用："+name)
			}
			return err
		}
	}
	return nil
}

func reserveProxySite(ctx context.Context, d proxyDomains, configJSON string) (string, error) {
	d, err := normalizeProxyDomains(d)
	if err != nil {
		return "", err
	}
	release, err := lockDomainNames(d.names()...)
	if err != nil {
		return "", err
	}
	defer release()
	if err := checkCreateSiteDomainAndMigration(ctx, d.Primary, d.Aliases); err != nil {
		return "", err
	}
	id := "proxy-" + uuid.NewString()
	tx, err := database.GetDB().BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "INSERT INTO proxy_sites(id,config_json) VALUES(?,?)", id, configJSON); err != nil {
		return "", err
	}
	if err = d.replace(ctx, tx, id); err != nil {
		return "", err
	}
	if err = tx.Commit(); err != nil {
		return "", err
	}
	return id, nil
}
