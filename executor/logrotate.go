package executor

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/naibabiji/wp-panel/database"
)

const (
	defaultSiteLogRetentionDays = 7
	siteLogrotateDir            = "/etc/logrotate.d"
	siteLogRoot                 = "/www/wwwlogs"
)

func cleanSiteLogrotateLogDir(logDir string) (string, error) {
	logDir = strings.TrimSpace(logDir)
	if logDir == "" {
		return "", fmt.Errorf("log directory is empty")
	}
	clean := path.Clean(logDir)
	if clean == "." || !strings.HasPrefix(clean, "/") {
		return "", fmt.Errorf("log directory must be absolute: %s", logDir)
	}
	if clean != siteLogRoot && !strings.HasPrefix(clean, siteLogRoot+"/") {
		return "", fmt.Errorf("log directory outside allowed root: %s", logDir)
	}
	return clean, nil
}

var siteArchiveMu sync.RWMutex
var standardLogNames = []string{"access.log", "error.log", "access-security.log", "wp-security.log", "wp-login-security.log", "wp-sqli-security.log", "php-error.log", "php-slow.log"}

// Only remove legacy files owned by this panel. An unknown configuration
// must not race the panel scheduler on the same logs.
func retireSystemRotation(domain string) error {
	if !IsValidDomain(domain) {
		return fmt.Errorf("invalid log domain")
	}
	file := path.Join(siteLogrotateDir, "wppanel-"+domain)
	data, e := os.ReadFile(file)
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	if !strings.HasPrefix(string(data), "# WP Panel Generated - "+domain+"\n") {
		return fmt.Errorf("unmanaged rotation: %s", domain)
	}
	return os.Remove(file)
}

func appendWebsiteRotations(spec *strings.Builder, now time.Time) (bool, error) {
	rows, err := database.GetDB().Query("SELECT domain,log_dir,log_retention_days FROM websites")
	if err != nil {
		return false, err
	}
	defer rows.Close()
	active := false
	var issues []error
	for rows.Next() {
		var domain, dir string
		var days int
		if e := rows.Scan(&domain, &dir, &days); e != nil {
			return false, e
		}
		clean, e := cleanSiteLogrotateLogDir(dir)
		if e != nil || !IsValidDomain(domain) || clean != path.Join(siteLogRoot, domain) {
			issues = append(issues, fmt.Errorf("invalid log location for %s", domain))
			continue
		}
		if e = retireSystemRotation(domain); e != nil {
			issues = append(issues, e)
			continue
		}
		if days <= 0 {
			continue
		}
		ready, e := appendLogRotation(spec, now, clean, days, standardLogNames)
		if e != nil {
			issues = append(issues, e)
		}
		active = active || ready
	}
	return active, errors.Join(append(issues, rows.Err())...)
}

// Separate state from the system logrotate job. Size is checked every minute,
// so a burst can temporarily exceed the rotation threshold.
func rotateSiteLogs(now time.Time) error {
	siteArchiveMu.Lock()
	defer siteArchiveMu.Unlock()

	if err := privateLogDirectory(proxyLogRoot); err != nil {
		return err
	}
	sites, err := ListProxySites()
	if err != nil {
		return err
	}
	var spec strings.Builder
	active, websiteErr := appendWebsiteRotations(&spec, now)
	issues := []error{websiteErr}
	for _, site := range sites {
		ready, err := site.appendLogRotation(&spec, now)
		if err != nil {
			issues = append(issues, fmt.Errorf("%s: %w", site.ID, err))
			continue
		}
		active = active || ready
	}
	cfg := path.Join(proxyLogRoot, "rotate.conf")
	if b, e := os.ReadFile(cfg); e != nil || string(b) != spec.String() {
		if err := writeFileAtomic(cfg, []byte(spec.String()), 0600); err != nil {
			return err
		}
	}
	if !active {
		return errors.Join(issues...)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "logrotate", "-s", path.Join(proxyLogRoot, "rotate.state"), cfg).CombinedOutput()
	if err != nil {
		issues = append(issues, fmt.Errorf("logrotate: %w %.300s", err, out))
	}
	return errors.Join(issues...)
}

// A damaged directory must not halt rotation for the other sites.
func (site ProxySite) appendLogRotation(spec *strings.Builder, now time.Time) (bool, error) {
	path, err := site.ProxyLogDirectory()
	if err != nil {
		return false, err
	}
	days := site.Config.LogRetentionDays
	if days < 1 || days > 365 {
		return false, errors.New("invalid proxy log retention")
	}

	return appendLogRotation(spec, now, path, days, standardLogNames[:2])
}

func renderRotation(dir string, days int, names []string) string {
	var files []string
	for _, name := range names {
		files = append(files, path.Join(dir, name))
	}
	return fmt.Sprintf(`%s {
 daily
 rotate %d
 maxage %d
 maxsize 32M
 missingok
 notifempty
 compress
 dateext
 dateformat -%%Y%%m%%d%%H%%M%%S
 copytruncate
 nosharedscripts
 postrotate
   case "$1" in
     */php-error.log) /usr/bin/chmod 0640 -- "$2" ;;
   esac
 endscript
}
`, strings.Join(files, " "), days, days)
}

func appendLogRotation(spec *strings.Builder, now time.Time, dir string, days int, names []string) (bool, error) {
	resolved, err := filepath.EvalSymlinks(dir)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil || resolved != dir {
		return false, fmt.Errorf("unsafe log directory %s", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, err
	}
	active := false
	archives := map[string][]os.FileInfo{}
	for _, entry := range entries {
		for _, base := range names {
			if entry.Name() != base && !isRotatedLogName(base, entry.Name()) {
				continue
			}
			st, e := entry.Info()
			if e != nil || !singleLogFile(st) {
				return false, fmt.Errorf("unsafe log file %s", entry.Name())
			}
			if entry.Name() == base {
				active = active || st.Size() > 0
			} else {
				archives[base] = append(archives[base], st)
			}
			break
		}
	}
	spec.WriteString(renderRotation(dir, days, names))
	var issues []error
	for _, items := range archives {
		sort.Slice(items, func(i, j int) bool {
			a, b := items[i], items[j]
			if a.ModTime().Equal(b.ModTime()) {
				return a.Name() > b.Name()
			}
			return a.ModTime().After(b.ModTime())
		})
		for i, f := range items {
			if i < days && now.Sub(f.ModTime()) <= time.Duration(days)*24*time.Hour {
				continue
			}
			if e := os.Remove(path.Join(dir, f.Name())); e != nil && !os.IsNotExist(e) {
				issues = append(issues, e)
			}
		}
	}
	return active, errors.Join(issues...)
}

func RunSiteLogRotation() {
	for {
		if err := rotateSiteLogs(time.Now()); err != nil {
			log.Printf("站点日志轮转失败: %v", err)
		}
		time.Sleep(time.Minute)
	}
}
