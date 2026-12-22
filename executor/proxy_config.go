package executor

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/naibabiji/wp-panel/config"
)

type ProxyOptions struct {
	MaxBodyMiB        int64 `json:"max_request_body_mib"`
	RequestBuffering  bool  `json:"request_buffering"`
	ResponseBuffering bool  `json:"response_buffering"`
	Websocket         *bool `json:"websocket,omitempty"`
	Connect           int   `json:"connect_timeout_s"`
	Read              int   `json:"read_timeout_s"`
	Send              int   `json:"send_timeout_s"`
}

type ProxyTarget struct {
	URL      string `json:"url"`
	HostMode string `json:"host_mode,omitempty"`
}

type ProxyRoute struct {
	ID       string      `json:"id"`
	Path     string      `json:"path"`
	Strip    bool        `json:"strip_prefix"`
	Upstream ProxyTarget `json:"upstream"`
}

type ProxyExpectation struct {
	Type  string `json:"type"`
	Value any    `json:"value"`
}

type ProxyHealth struct {
	Route  string            `json:"route_id,omitempty"`
	Path   string            `json:"path"`
	Status int               `json:"expected_status"`
	Expect *ProxyExpectation `json:"expect,omitempty"`
}

type ProxyApplication struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Version      string `json:"version,omitempty"`
	Instance     string `json:"instance_id,omitempty"`
	InstanceName string `json:"instance_name,omitempty"`
}

type ProxyRequirements struct {
	HTTPS bool `json:"https"`
	Root  bool `json:"root_path"`
}

type ProxyConfig struct {
	ErrorLog         bool              `json:"error_log"`
	LogRetentionDays int               `json:"log_retention_days,omitempty"`
	LogMode          string            `json:"log_mode,omitempty"`
	CDNGroupIDs      []int             `json:"cdn_realip_group_ids,omitempty"`
	Routes           []ProxyRoute      `json:"routes"`
	Options          ProxyOptions      `json:"proxy"`
	Health           *ProxyHealth      `json:"health,omitempty"`
	Application      *ProxyApplication `json:"application,omitempty"`
	Requirements     ProxyRequirements `json:"requirements"`
	HTTPS            bool              `json:"https"`
}

var (
	proxyTargetRE = regexp.MustCompile(`^http://(127\.0\.0\.1|\[::1\]):([1-9][0-9]{0,4})/?$`)
	proxyPathRE   = regexp.MustCompile(`^/([a-zA-Z0-9_-]+/)*$`)
	proxyKeyRE    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,95}$`)
	healthPathRE  = regexp.MustCompile(`^/([A-Za-z0-9._~-]+/)*[A-Za-z0-9._~-]*$`)
)

func validateProxyTarget(t ProxyTarget) error {
	m := proxyTargetRE.FindStringSubmatch(t.URL)
	if m == nil || (t.HostMode != "" && t.HostMode != "original" && t.HostMode != "upstream") {
		return errors.New("请填写本机 HTTP 地址，例如 http://127.0.0.1:18863")
	}
	port, _ := strconv.Atoi(m[2])
	cfg := config.AppConfig
	if port > 65535 || cfg == nil {
		return errors.New("上游端口或配置无效")
	}
	switch port {
	case 80, 443, 22, 2375, 2376, 3306, 6379, cfg.Panel.Port, cfg.Panel.TLSPort, cfg.MariaDB.Port:
		return errors.New("上游端口无效或属于受保护服务")
	}
	return nil
}

func (c *ProxyConfig) normalize() error {
	if c.LogRetentionDays < 0 || c.LogRetentionDays > 365 {
		return errors.New("无效的反代日志保留天数")
	}
	if c.LogMode != "" && c.LogMode != "detail" && !ValidAccessLogMode(c.LogMode) {
		return errors.New("无效的反代日志模式")
	}
	if len(c.Routes) == 0 || len(c.Routes) > 32 {
		return errors.New("需要 1 至 32 条路由")
	}
	paths, ids := map[string]bool{}, map[string]bool{}
	for i := range c.Routes {
		r := &c.Routes[i]
		if !proxyKeyRE.MatchString(r.ID) || ids[r.ID] || paths[r.Path] || len(r.Path) > 256 || !proxyPathRE.MatchString(r.Path) || r.Path == "/" && r.Strip {
			return errors.New("路由名称或路径重复或无效，根路径不能移除前缀")
		}
		paths[r.Path] = true
		ids[r.ID] = true
		if err := validateProxyTarget(r.Upstream); err != nil {
			return err
		}
		r.Upstream.URL = strings.TrimSuffix(r.Upstream.URL, "/")
		if r.Upstream.HostMode == "" {
			r.Upstream.HostMode = "original"
		}
	}
	if c.Requirements.Root && !paths["/"] || c.Requirements.HTTPS && !c.HTTPS {
		return errors.New("未满足应用的根路径或 HTTPS 要求")
	}
	o := &c.Options
	if o.MaxBodyMiB < 0 || o.MaxBodyMiB > (1<<43)-1 {
		return errors.New("上传上限无效")
	}
	for k, def := range map[*int]int{&o.Connect: 10, &o.Read: 300, &o.Send: 300} {
		if *k == 0 {
			*k = def
		}
		if *k < 1 || *k > 86400 {
			return errors.New("超时须为 1 至 86400 秒")
		}
	}
	if a := c.Application; a != nil {
		if !proxyKeyRE.MatchString(a.ID) || a.Instance != "" && !proxyKeyRE.MatchString(a.Instance) || strings.TrimSpace(a.Name) == "" || utf8.RuneCountInString(a.Name) > 160 || utf8.RuneCountInString(a.Version) > 160 || utf8.RuneCountInString(a.InstanceName) > 160 {
			return errors.New("应用标识或名称不合法")
		}
	}
	if h := c.Health; h != nil {
		if h.Route == "" && len(c.Routes) == 1 {
			h.Route = c.Routes[0].ID
		}
		if !ids[h.Route] || len(h.Path) > 512 || !healthPathRE.MatchString(h.Path) || path.Clean(h.Path) != strings.TrimSuffix(h.Path, "/") && h.Path != "/" || h.Status < 200 || h.Status > 599 {
			return errors.New("健康检查路径、路由或状态码无效")
		}
		if e := h.Expect; e != nil {
			_, b := e.Value.(bool)
			s, t := e.Value.(string)
			if !(e.Type == "json" && b || e.Type == "text" && t && len(s) > 0 && utf8.RuneCountInString(s) <= 160) {
				return errors.New("健康检查匹配值无效")
			}
		}
	}
	return nil
}

// Called under GlobalAdminer.mu when committing a new or changed target.
func (c ProxyConfig) checkAdminerLocked() error {
	for _, r := range c.Routes {
		u, err := url.Parse(r.Upstream.URL)
		if err != nil {
			return err
		}
		for _, inst := range GlobalAdminer.instances {
			if inst.backend != nil && inst.backend.Port() == u.Port() {
				return fmt.Errorf("端口 %s 正由 Adminer 使用", u.Port())
			}
		}
	}
	return nil
}
