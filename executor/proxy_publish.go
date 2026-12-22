package executor

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/naibabiji/wp-panel/config"
	"github.com/naibabiji/wp-panel/database"
)

// All filenames are panel generated. No application directory is accepted.
var proxyChallengeBase = "/var/lib/wp-panel-acme"
var proxyObtain = obtainLegoCert
var proxyReload = func() error {
	out, err := exec.Command("nginx", "-t").CombinedOutput()
	if err != nil {
		if strings.Contains(string(out), `unknown "wpp_proxy_connection" variable`) {
			return errors.New("Nginx 缺少反向代理的 WebSocket 配置，请检查面板启动日志并重启面板")
		}
		return errors.New("Nginx 配置检查失败，请检查 Nginx 配置")
	}
	if strings.Contains(string(out), "conflicting server name") {
		return errors.New("Nginx 已有冲突的域名配置，请检查现有站点的域名")
	}
	if err := exec.Command("nginx", "-s", "reload").Run(); err != nil {
		return errors.New("Nginx 重载失败")
	}
	return nil
}
var proxyPublishMu sync.Mutex

func validateProxyPaths() error {
	cfg := config.AppConfig
	if cfg == nil {
		return errors.New("面板配置不可用")
	}
	for _, dir := range []string{cfg.Paths.NginxSitesEnabled, cfg.Paths.Certificates, proxyChallengeBase} {
		if !filepath.IsAbs(dir) || filepath.Clean(dir) == "/" {
			return errors.New("反代入口目录未配置")
		}
	}
	return nil
}

func (s ProxySite) root() string { return filepath.Join(proxyChallengeBase, s.ID) }

func (s ProxySite) certBase() string { return filepath.Join(config.AppConfig.Paths.Certificates, s.ID) }

func (s ProxySite) certPath() (string, error) {
	if s.Cert == "" {
		if s.Source != "" {
			return "", errors.New("入口缺少证书路径")
		}
		return "", nil
	}
	if !strings.HasPrefix(s.Cert, "cert-") || !proxyKeyRE.MatchString(s.Cert) {
		return "", errors.New("证书路径无效")
	}
	return filepath.Join(s.certBase(), s.Cert), nil
}

func (s ProxySite) content() (string, error) {
	if s.State != "active" {
		return "", nil
	}
	cert, err := s.certPath()
	if err != nil {
		return "", err
	}
	format, access, e := s.logDirectives()
	if e != nil {
		return "", e
	}
	content, e := renderProxyServer(s.proxyDomains, s.Config, s.root(), cert, access)
	return format + content, e
}

func (s ProxySite) confPath() string {
	return filepath.Join(config.AppConfig.Paths.NginxSitesEnabled, s.ID+".conf")
}

func replaceProxyFile(path, content string) error {
	if content == "" {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	return writeFileAtomic(path, []byte(content), 0600)
}

// Roll back both the file and the live configuration on publication or commit failure.
func switchProxyFile(path, content string, commit func() error) error {
	proxyPublishMu.Lock()
	defer proxyPublishMu.Unlock()
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return errors.New("反代配置路径已被其他资源占用")
	}
	old, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if string(old) == content {
		return commit()
	}
	if err = replaceProxyFile(path, content); err != nil {
		return err
	}
	if err = proxyReload(); err == nil {
		err = commit()
	}
	if err == nil {
		return nil
	}
	if undo := replaceProxyFile(path, string(old)); undo != nil {
		return errors.Join(err, fmt.Errorf("恢复配置失败: %w", undo))
	}
	if undo := proxyReload(); undo != nil {
		return errors.Join(err, errors.New("旧配置已恢复，重载结果需核对"))
	}
	return err
}

func noopProxyCommit() error { return nil }

func checkProxyCertificate(dir string, names []string) (time.Time, error) {
	pair, err := tls.LoadX509KeyPair(filepath.Join(dir, "fullchain.pem"), filepath.Join(dir, "privkey.pem"))
	if err != nil {
		return time.Time{}, errors.New("证书和私钥无效或不匹配")
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil || leaf.IsCA || time.Now().Before(leaf.NotBefore) || !time.Now().Before(leaf.NotAfter) {
		return time.Time{}, errors.New("证书不在有效期内")
	}
	for _, name := range names {
		if leaf.VerifyHostname(name) != nil {
			return time.Time{}, errors.New("证书未覆盖 " + name)
		}
	}
	return leaf.NotAfter, nil
}

func (s *ProxySite) issue(p *ProxyChange, manual bool) error {
	if err := os.MkdirAll(s.certBase(), 0700); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(s.certBase(), "cert-")
	if err != nil {
		return err
	}
	defer func() {
		if s.Cert != filepath.Base(dir) {
			_ = os.RemoveAll(dir)
		}
	}()
	if manual {
		if err := os.WriteFile(filepath.Join(dir, "fullchain.pem"), []byte(p.Certificate), 0644); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "privkey.pem"), []byte(p.Key), 0600); err != nil {
			return err
		}
	} else {
		if _, err := proxyObtain(s.Primary, strings.Join(s.Aliases, "\n"), s.root(), dir); err != nil {
			return errors.New("自动签发失败，请核对域名解析和 80 端口")
		}
	}
	expiry, err := checkProxyCertificate(dir, s.names())
	if err != nil {
		return err
	}
	s.Expiry = &expiry
	s.Cert = filepath.Base(dir)
	s.Source = "auto"
	s.LastError = ""
	if manual {
		s.Source = "manual"
	}
	return nil
}

// Keep the old virtual host serving while validating newly added names.
// New names are challenge-only until the complete certificate is ready.
func stageProxyChallenge(prev, s ProxySite) (func() error, error) {
	if s.State != "active" {
		return nil, errors.New("请先启用入口再申请证书")
	}
	if err := os.MkdirAll(s.root(), 0755); err != nil {
		return nil, err
	}
	old, err := prev.content()
	if err != nil {
		return nil, err
	}
	var add []string
	for _, n := range s.names() {
		if prev.State != "active" || !slices.Contains(prev.names(), n) {
			add = append(add, n)
		}
	}
	candidate := old
	if len(add) > 0 {
		extra, err := renderProxyNginx(proxyDomains{add[0], add[1:]}, s.Config, s.root(), "")
		if err != nil {
			return nil, err
		}
		candidate += extra
	}
	if err = switchProxyFile(s.confPath(), candidate, noopProxyCommit); err != nil {
		return nil, err
	}
	return func() error { return switchProxyFile(s.confPath(), old, noopProxyCommit) }, nil
}

func publishProxyChange(ctx context.Context, prev, s ProxySite, p *ProxyChange, changedNames bool) (ProxySite, error) {
	undo := noopProxyCommit
	var err error
	if p.Action == "manual" {
		if err = s.issue(p, true); err != nil {
			return prev, err
		}
	} else if s.Config.HTTPS && (p.Action == "auto" || p.Action == "create" || changedNames && s.Source == "auto") {
		undo, err = stageProxyChallenge(prev, s)
		if err != nil {
			return prev, err
		}
		if err = s.issue(p, false); err != nil {
			if p.Action != "create" {
				return prev, errors.Join(err, undo())
			}
			// Retain a retryable, challenge-only entry. Never downgrade to plaintext.
			s.LastError = err.Error()
		}
	} else if changedNames && s.Source == "manual" {
		dir, e := s.certPath()
		if e != nil {
			return prev, e
		}
		if _, e = checkProxyCertificate(dir, s.names()); e != nil {
			return prev, e
		}
	}
	if err = commitProxySite(ctx, s); err != nil {
		undoErr := undo()
		// Never discard keys while a failed rollback could still refer to them.
		if undoErr == nil && s.Cert != "" && s.Cert != prev.Cert {
			if dir, e := s.certPath(); e == nil {
				if data, e := os.ReadFile(s.confPath()); os.IsNotExist(e) || e == nil && !strings.Contains(string(data), dir+"/") {
					logRecoveryFailure("清理反代候选证书", os.RemoveAll(dir))
				}
			}
		}
		return prev, errors.Join(err, undoErr)
	}
	if prev.Cert != "" && prev.Cert != s.Cert {
		if dir, e := prev.certPath(); e == nil {
			logRecoveryFailure("清理旧反代证书", os.RemoveAll(dir))
		}
	}
	if s.State == "deleting" {
		if err = errors.Join(os.RemoveAll(s.root()), os.RemoveAll(s.certBase())); err != nil {
			return s, err
		}
		dir, e := s.logDirectory()
		if e != nil {
			return s, e
		}
		if e = os.RemoveAll(dir); e != nil {
			return s, e
		}
		_, err = database.GetDB().Exec("DELETE FROM proxy_sites WHERE id=? AND state='deleting'", s.ID)
		return s, err
	}
	return GetProxySite(s.ID)
}

func commitProxySite(ctx context.Context, s ProxySite) error {
	content, err := s.content()
	if err != nil {
		return err
	}
	GlobalAdminer.mu.Lock()
	defer GlobalAdminer.mu.Unlock()
	if s.State == "active" {
		if err = s.Config.checkAdminerLocked(); err != nil {
			return err
		}
	}
	tx, err := database.GetDB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = s.save(ctx, tx); err != nil {
		return err
	}
	return switchProxyFile(s.confPath(), content, tx.Commit)
}

func regenerateProxy(id string) error {
	if err := validateProxyPaths(); err != nil {
		return err
	}
	f, err := lockProxySite(id)
	if err != nil {
		return err
	}
	defer f.Close()
	s, err := GetProxySite(id)
	if err != nil {
		return err
	}
	content, err := s.content()
	if err != nil {
		return err
	}
	return switchProxyFile(s.confPath(), content, noopProxyCommit)
}
