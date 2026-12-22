package executor

import (
	"bufio"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/naibabiji/wp-panel/models"
)

func ValidAccessLogMode(mode string) bool {
	return mode == "basic" || mode == "off" || mode == "full" || mode == "error_only"
}

const logTimingFields = `"status":$status,"bytes":$body_bytes_sent,"duration":$request_time,"connect":"$upstream_connect_time","response":"$upstream_response_time","upstream":"$upstream_status","cache":"$upstream_cache_status"`

const siteLogTemplate = `    {{if eq .NginxErrorLog 1}}error_log /www/wwwlogs/{{.Domain}}/error.log error;{{else if eq .NginxErrorLog 0}}error_log /dev/null;{{end}}
    {{if eq .AccessLogMode "full"}}
    access_log /www/wwwlogs/{{.Domain}}/access.log wppanel_combined if=$wp_hc_loggable;
    {{else if eq .AccessLogMode "error_only"}}
    access_log /www/wwwlogs/{{.Domain}}/access.log wppanel_combined if=$wp_loggable;
    {{else if eq .AccessLogMode "basic"}}
    access_log /www/wwwlogs/{{.Domain}}/access.log wppanel_basic if=$wp_hc_loggable;
    access_log /www/wwwlogs/{{.Domain}}/access-security.log wppanel_combined if=$wp_access_security;
    {{else if eq .SiteType "php"}}
    access_log off;
    {{else}}
    access_log /www/wwwlogs/{{.Domain}}/access.log wppanel_combined if=$wp_access_log_disabled;
    {{end}}`

func (s ProxySite) DiagnosticSite() (*models.Website, error) {
	dir, err := s.ProxyLogDirectory()
	if err != nil {
		return nil, err
	}
	return &models.Website{ID: s.LogSiteID, SiteType: "proxy", Domain: s.Primary, LogDir: dir, AccessLogMode: s.Config.LogMode, LogRetentionDays: s.Config.LogRetentionDays, NginxErrorLog: boolInt(s.Config.ErrorLog)}, nil
}

func analysisFiles(site *models.Website, detail bool) ([]string, error) {
	dir := filepath.Clean(site.LogDir)
	if !filepath.IsAbs(dir) {
		return nil, fmt.Errorf("invalid site log directory")
	}
	if site.SiteType == "proxy" {
		s := ProxySite{ID: filepath.Base(dir)}
		expected, err := s.ProxyLogDirectory()
		if err != nil || dir != expected {
			return nil, fmt.Errorf("invalid proxy log directory")
		}
	}
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) && site.SiteType == "proxy" {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read site log directory: %w", err)
	}
	var files []string
	for _, entry := range entries {
		name := entry.Name()
		if !isAnalyzableLogName(name) || detail && !strings.HasPrefix(name, "access.log") && !strings.HasPrefix(name, "wp-security.log") || site.SiteType == "proxy" && !proxyLogName.MatchString(name) {
			continue
		}
		st, e := entry.Info()
		if e != nil || !singleLogFile(st) {
			continue
		}
		path := filepath.Join(dir, name)
		if resolved, e := filepath.EvalSymlinks(path); e == nil && resolved == path {
			files = append(files, path)
		}
	}
	sortLogFilesNewestFirst(files)
	return files, nil
}

func singleLogFile(st os.FileInfo) bool {
	sys, ok := st.Sys().(*syscall.Stat_t)
	return st.Mode().IsRegular() && ok && sys.Nlink == 1
}
func scanLogFile(path string, consume func(string) bool) error {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !singleLogFile(st) {
		return os.ErrPermission
	}
	var reader io.Reader = f
	if strings.HasSuffix(path, ".gz") {
		gz, gzipErr := gzip.NewReader(f)
		if gzipErr != nil {
			return gzipErr
		}
		defer gz.Close()
		reader = gz
	}
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		if !consume(scanner.Text()) {
			break
		}
	}
	return scanner.Err()
}
