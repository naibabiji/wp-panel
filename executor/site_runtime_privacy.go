package executor

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/naibabiji/wp-panel/config"
	"github.com/naibabiji/wp-panel/database"
)

// Site accounts have their own primary group. Never make a protected tree
// accessible via a fallback service group.
func sitePrivateGID(name string) (int, error) {
	if !aiDevelopmentUserPattern.MatchString(name) {
		return 0, errors.New("invalid site account")
	}
	u, err := user.Lookup(name)
	if err != nil {
		return 0, err
	}
	g, err := user.LookupGroup(name)
	if err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(g.Gid)
	if err != nil || n <= 0 || u.Gid != g.Gid || u.Uid == "0" {
		return 0, errors.New("site private group mismatch")
	}
	return n, nil
}

// Only operate on a direct child of the managed, root-controlled parent.
// Pin the inode before changing ownership. Never recurse through log entries.
func privateSiteDirectory(path string, gid int) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || gid <= 0 {
		return errors.New("invalid private directory")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !os.SameFile(info, st) {
		return errors.New("private directory changed")
	}
	if uid, group, ok := wpInventoryFileOwner(st); ok && uid == 0 && group == gid && st.Mode().Perm() == 0750 {
		return nil
	}
	if err = f.Chown(0, gid); err != nil {
		return err
	}
	return f.Chmod(0750)
}

func protectSiteLogs(dir, name string) error {
	gid, err := sitePrivateGID(name)
	if err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
		return err
	}
	if err := privateSiteDirectory(dir, gid); err != nil {
		return err
	}
	// FPM and SSH share a site account. Only the current PHP error log
	// needs group write access, never the directory or Nginx logs.
	return preparePHPErrorLog(dir, gid)
}

func preparePHPErrorLog(dir string, gid int) error {
	path := filepath.Join(dir, "php-error.log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !ok || !st.Mode().IsRegular() || sys.Nlink != 1 || gid <= 0 {
		return errors.New("unsafe PHP error log")
	}
	if sys.Uid == 0 && int(sys.Gid) == gid && st.Mode().Perm() == 0660 {
		return nil
	}
	if err := f.Chown(0, gid); err != nil {
		return err
	}
	return f.Chmod(0660)
}

func privateConfigFile(path string) error {
	st, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if uid, _, ok := wpInventoryFileOwner(st); !st.Mode().IsRegular() || ok && uid != os.Geteuid() {
		return fmt.Errorf("unexpected configuration file %s", path)
	}
	if st.Mode().Perm()&0077 == 0 {
		return nil
	}
	return os.Chmod(path, 0600)
}

// Reconcile pre-upgrade files before serving HTTP or regenerating sites.
func ProtectSiteRuntimeFiles(cfg *config.Config) error {
	rows, err := database.GetDB().Query("SELECT domain,system_user,log_dir,nginx_conf_path,php_pool_path FROM websites")
	if err != nil {
		return err
	}
	defer rows.Close()
	var issues []error
	for rows.Next() {
		var domain, name, dir, conf, pool string
		if err = rows.Scan(&domain, &name, &dir, &conf, &pool); err != nil {
			return err
		}
		if !IsValidDomain(domain) || dir != filepath.Join(cfg.Paths.WWWLogs, domain) || filepath.Dir(conf) != cfg.Paths.NginxSitesAvailable || filepath.Dir(pool) != cfg.Paths.PHPFPMPool {
			issues = append(issues, fmt.Errorf("unexpected runtime paths for %s", domain))
			continue
		}
		issues = append(issues, privateConfigFile(conf), privateConfigFile(pool), protectSiteLogs(dir, name))
	}
	if err = rows.Err(); err != nil {
		return err
	}
	sites, err := ListProxySites()
	if err != nil {
		return err
	}
	for _, s := range sites {
		if proxyLogID.MatchString(s.ID) {
			issues = append(issues, privateConfigFile(s.confPath()))
		}
	}
	for _, path := range []string{"/etc/nginx/nginx.conf", "/etc/nginx/conf.d/wppanel.conf", "/etc/nginx/conf.d/wppanel.conf.wppanel.bak"} {
		issues = append(issues, privateConfigFile(path))
	}
	return errors.Join(issues...)
}

func nginxRuntimeSummary(data []byte) string {
	var out strings.Builder
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(strings.SplitN(line, "#", 2)[0])
		if len(fields) != 2 || !strings.HasSuffix(fields[1], ";") {
			continue
		}
		switch fields[0] {
		case "worker_processes", "worker_connections", "keepalive_timeout", "client_max_body_size", "gzip", "sendfile", "server_tokens":
			if strings.Trim(fields[1], "0123456789kmghsKMGonfaut;") == "" {
				fmt.Fprintf(&out, "%s %s\n", fields[0], fields[1])
			}
		}
	}
	return out.String()
}

// Domain A's pre snippet shares a filename with A.pre's main snippet.
// Do not expose ambiguous files through either account.
func sharedRuntimeSnippet(domain, path string) (bool, error) {
	var other string
	switch path {
	case filepath.Join(nginxCustomDir, domain+".pre.conf"):
		other = domain + ".pre"
	case filepath.Join(nginxCustomDir, domain+".conf"):
		var ok bool
		other, ok = strings.CutSuffix(domain, ".pre")
		if !ok {
			return false, nil
		}
	default:
		return false, nil
	}
	db := database.GetDB()
	if db == nil {
		return false, errors.New("missing site ownership database")
	}
	var shared bool
	err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM websites WHERE domain=? COLLATE NOCASE)", other).Scan(&shared)
	return shared, err
}

func siteRuntimeSnapshot(site AIDevelopmentSite) ([]byte, error) {
	cfg := config.AppConfig
	if cfg == nil || !IsValidDomain(site.Domain) || filepath.Dir(site.NginxConfPath) != cfg.Paths.NginxSitesAvailable || filepath.Dir(site.PHPPoolPath) != cfg.Paths.PHPFPMPool {
		return nil, errors.New("invalid site configuration paths")
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "# %s — read-only snapshot. Check the file modification time.\n# Global Nginx settings (selected directives, overrides may apply)\n", site.Domain)
	for _, path := range []string{"/etc/nginx/nginx.conf", "/etc/nginx/conf.d/wppanel.conf"} {
		if data, err := os.ReadFile(path); err == nil {
			b.WriteString(nginxRuntimeSummary(data))
		}
	}
	for _, path := range []string{site.NginxConfPath, filepath.Join(nginxCustomDir, site.Domain+".pre.conf"), filepath.Join(nginxCustomDir, site.Domain+".conf"), site.PHPPoolPath} {
		fmt.Fprintf(&b, "\n# ---- %s ----\n", filepath.Base(path))
		shared, err := sharedRuntimeSnippet(site.Domain, path)
		if err != nil {
			return nil, err
		}
		if shared {
			b.WriteString("# omitted: ambiguous configuration ownership\n")
			continue
		}
		st, err := os.Lstat(path)
		if os.IsNotExist(err) {
			b.WriteString("# not configured\n")
			continue
		}
		if err != nil || !st.Mode().IsRegular() || st.Size() > 4<<20 {
			return nil, errors.New("invalid site configuration file")
		}
		if uid, _, ok := wpInventoryFileOwner(st); ok && uid != os.Geteuid() {
			return nil, errors.New("unexpected site configuration owner")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if path == site.PHPPoolPath {
			for _, line := range strings.Split(string(data), "\n") {
				key, _, ok := strings.Cut(strings.TrimSpace(line), "=")
				if !ok {
					continue
				}
				switch strings.TrimSpace(key) {
				case "pm", "pm.max_children", "php_admin_value[memory_limit]", "php_admin_value[upload_max_filesize]", "php_admin_value[post_max_size]", "php_admin_value[max_execution_time]", "php_admin_value[disable_functions]", "php_admin_value[open_basedir]":
					b.WriteString(line + "\n")
				}
			}
		} else {
			b.Write(data)
			b.WriteByte('\n')
		}
	}
	return b.Bytes(), nil
}

func refreshSiteRuntimeSnapshot(site AIDevelopmentSite) error {
	gid, err := sitePrivateGID(site.SystemUser)
	if err != nil {
		return err
	}
	home := aiDevelopmentHome(site.SystemUser)
	if err = privateSiteDirectory(home, gid); err != nil {
		return err
	}
	dst := filepath.Join(home, "WP-PANEL-RUNTIME.conf")
	data, err := siteRuntimeSnapshot(site)
	if err != nil {
		_ = os.Remove(dst)
		return err
	}
	if old, e := os.ReadFile(dst); e == nil && bytes.Equal(old, data) {
		return nil
	}
	return writeAIDevelopmentFile(dst, data, 0444)
}

func RefreshRuntimeSnapshots() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		db := database.GetDB()
		rows, err := db.Query("SELECT site_id FROM website_ai_development_access WHERE status='enabled'")
		if err != nil {
			continue
		}
		var ids []int
		for rows.Next() {
			var id int
			if rows.Scan(&id) == nil {
				ids = append(ids, id)
			}
		}
		rows.Close()
		for _, id := range ids {
			if !TryAcquireSiteOpLock(id, "runtime_snapshot") {
				continue
			}
			var s AIDevelopmentSite
			err = db.QueryRow("SELECT w.domain,w.system_user,w.nginx_conf_path,w.php_pool_path FROM websites w JOIN website_ai_development_access a ON a.site_id=w.id WHERE w.id=? AND a.status='enabled' AND a.operation=''", id).Scan(&s.Domain, &s.SystemUser, &s.NginxConfPath, &s.PHPPoolPath)
			if err == nil {
				if e := refreshSiteRuntimeSnapshot(s); e != nil {
					log.Printf("站点 %d 只读配置刷新失败: %v", id, e)
				}
			}
			ReleaseSiteOpLock(id)
		}
	}
}
