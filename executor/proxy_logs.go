package executor

import (
	"errors"
	"fmt"

	"os"

	"path/filepath"
	"regexp"
	"strings"
)

const defaultProxyRetention = defaultSiteLogRetentionDays

var proxyLogRoot = "/var/lib/wp-panel-proxy-logs"
var proxyLogID = regexp.MustCompile(`^proxy-[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)
var proxyLogName = regexp.MustCompile(`^(?:access|error)\.log(?:-[0-9]{14}(?:\.gz)?)?$`)

func IsProxyLogFile(kind, name string) bool {
	return (kind == "access" || kind == "error") && strings.HasPrefix(name, kind+".") && proxyLogName.MatchString(name)
}

// Validate both managed components without creating missing directories on reads.
func (s ProxySite) ProxyLogDirectory() (string, error) {
	dir, err := s.logDirectory()
	if err != nil {
		return "", err
	}
	for _, path := range []string{proxyLogRoot, dir} {
		if err := checkLogDirectory(path); err != nil && !os.IsNotExist(err) {
			return "", err
		}
	}
	return dir, nil
}

func (s ProxySite) logDirectory() (string, error) {
	if !proxyLogID.MatchString(s.ID) || !filepath.IsAbs(proxyLogRoot) || !proxySafeFile.MatchString(proxyLogRoot) {
		return "", errors.New("invalid proxy log path")
	}
	return filepath.Join(proxyLogRoot, s.ID), nil
}

func privateLogDirectory(dir string) error {
	if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
		return err
	}
	return checkLogDirectory(dir)
}
func checkLogDirectory(dir string) error {
	st, e := os.Lstat(dir)
	if e != nil {
		return e
	}
	if !st.IsDir() || st.Mode().Perm() != 0700 {
		return errors.New("反代日志目录权限异常")
	}
	if uid, _, ok := wpInventoryFileOwner(st); ok && uid != os.Geteuid() {
		return errors.New("反代日志目录归属异常")
	}
	return nil
}

func (s ProxySite) logDirectives() (string, string, error) {
	if s.Config.LogMode == "off" && !s.Config.ErrorLog {
		return "", "access_log off; error_log /dev/null;", nil
	}
	dir, e := s.logDirectory()
	if e != nil {
		return "", "", e
	}
	if e = privateLogDirectory(proxyLogRoot); e != nil {
		return "", "", e
	}
	if e = privateLogDirectory(dir); e != nil {
		return "", "", e
	}
	for _, base := range []string{"access.log", "error.log"} {
		if st, err := os.Lstat(filepath.Join(dir, base)); err == nil && !st.Mode().IsRegular() || err != nil && !os.IsNotExist(err) {
			return "", "", errors.New("反代日志路径异常")
		}
	}
	errorLog := "error_log /dev/null;"
	if s.Config.ErrorLog {
		errorLog = "error_log " + dir + "/error.log error;"
	}
	if s.Config.LogMode == "off" {
		return "", "access_log off; " + errorLog, nil
	}
	name := "wppl_" + strings.ReplaceAll(s.ID, "-", "")
	extra := ""
	if s.Config.LogMode == "detail" {
		extra = `,"ip":"$remote_addr","path":"$uri","ua":"$http_user_agent"`
	}
	condition := ""
	if s.Config.LogMode == "full" || s.Config.LogMode == "error_only" {
		extra = `,"ip":"$remote_addr","path":"$request_uri","referrer":"$http_referer","ua":"$http_user_agent"`
		if s.Config.LogMode == "error_only" {
			condition = " if=$wp_loggable"
		}
	}
	format := fmt.Sprintf(`log_format %s escape=json '{"time":"$time_iso8601","route":"$wpp_route","method":"$request_method",`+logTimingFields+`%s}';
`, name, extra)
	return format, fmt.Sprintf("access_log %s/access.log %s%s; %s", dir, name, condition, errorLog), nil
}
