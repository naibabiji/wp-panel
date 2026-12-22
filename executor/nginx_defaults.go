package executor

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var errHTTPDefaultConflict = errors.New("80 端口已有默认主机，面板的 HTTP 默认拒绝规则未能更新，请核对现有 default_server 配置")

// Set once during startup, before the router starts serving requests.
var nginxHTTPConflict bool

func NginxHTTPDefaultConflict() bool { return nginxHTTPConflict }

func installNginxDefaults(dir, root string, run func(...string) error) error {
	defaults := filepath.Join(dir, "conf.d/wppanel-ssl-default.conf")
	mapping := filepath.Join(dir, "conf.d/wppanel-proxy-map.conf")
	old, err := os.ReadFile(defaults)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	// Earlier development builds shipped the map inside the default hosts.
	// Stage both changes before testing so nginx never loads two definitions.
	if string(old) == strings.Replace(nginxDefaultServers, "server {", nginxProxyMap+"server {", 1) {
		if _, err := os.Lstat(mapping); !os.IsNotExist(err) {
			return errors.New("无法安全迁移已有反代映射配置")
		}
		if err := writeFileAtomic(mapping, []byte(nginxProxyMap), 0644); err != nil {
			return err
		}
		if err := publishNginxConfig(defaults, nginxDefaultServers, run); err != nil {
			return errors.Join(err, os.Remove(mapping))
		}
		return nil
	}
	// A custom HTTP default must not prevent WebSocket proxying.
	if err := publishNginxConfig(mapping, nginxProxyMap, run); err != nil {
		return fmt.Errorf("反代映射配置失败: %w", err)
	}
	if string(old) == nginxDefaultServers {
		return nil
	}
	link := filepath.Join(dir, "sites-enabled/default")
	if !debianWelcomeSite(dir, root) {
		return publishNginxConfig(defaults, nginxDefaultServers, run)
	}
	backup, err := os.MkdirTemp(dir, "wppanel-default-backup-")
	if err != nil {
		return err
	}
	source := filepath.Join(dir, "sites-available/default")
	data, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(backup, "default.conf"), data, 0600); err != nil {
		return err
	}
	saved := filepath.Join(backup, "default")
	if err = os.Rename(link, saved); err != nil {
		return err
	}
	if err = publishNginxConfig(defaults, nginxDefaultServers, run); err != nil {
		return errors.Join(err, os.Rename(saved, link))
	}
	log.Printf("[WP-Panel] 已停用 Debian 欢迎页，原配置和链接备份在 %s", backup)
	return nil
}

var panelLimitLine = regexp.MustCompile(`^limit_req zone=wp_(req|bot)_limit burst=[0-9]+ nodelay;$`)

func debianWelcomeSite(dir, root string) bool {
	source := filepath.Join(dir, "sites-available/default")
	target, err := os.Readlink(filepath.Join(dir, "sites-enabled/default"))
	if err != nil || target != source {
		return false
	}
	st, err := os.Lstat(source)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 64<<10 {
		return false
	}
	data, err := os.ReadFile(source)
	if err != nil {
		return false
	}
	var lines []string
	for _, line := range strings.Split(string(data), "\n") {
		line, _, _ = strings.Cut(line, "#")
		line = strings.TrimSpace(line)
		if line != "" && !panelLimitLine.MatchString(line) {
			lines = append(lines, line)
		}
	}
	const stock = "server { listen 80 default_server; listen [::]:80 default_server; root /var/www/html; index index.html index.htm index.nginx-debian.html; server_name _; location / { try_files $uri $uri/ =404; } }"
	if strings.Join(lines, " ") != stock {
		return false
	}
	st, err = os.Lstat(root)
	if err != nil || !st.IsDir() {
		return false
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 || entries[0].Name() != "index.nginx-debian.html" {
		return false
	}
	page := filepath.Join(root, entries[0].Name())
	st, err = os.Lstat(page)
	if err != nil || !st.Mode().IsRegular() || st.Size() != 615 {
		return false
	}
	html, err := os.ReadFile(page)
	return err == nil && fmt.Sprintf("%x", sha256.Sum256(html)) == "fb47468a2cd3953c7131431991afcc6a2703f14640520102eea0a685a7e8d6de"
}
