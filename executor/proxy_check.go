package executor

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type ProxyCheck struct {
	Route     string `json:"route_id"`
	Connected bool   `json:"connected"`
	Status    int    `json:"http_status,omitempty"`
	Code      string `json:"code"`
	Duration  int64  `json:"latency_ms"`
}

func CheckProxy(ctx context.Context, d ProxyDraft) ([]ProxyCheck, error) {
	if err := d.Normalize(); err != nil {
		return nil, err
	}
	GlobalAdminer.mu.Lock()
	err := d.Config.checkAdminerLocked()
	GlobalAdminer.mu.Unlock()
	if err != nil {
		return nil, err
	}
	checks := make([]ProxyCheck, len(d.Config.Routes))
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	for i, r := range d.Config.Routes {
		start := time.Now()
		checks[i] = checkProxyRoute(ctx, d, r)
		checks[i].Duration = time.Since(start).Milliseconds()
	}
	return checks, nil
}

func checkProxyRoute(parent context.Context, d ProxyDraft, r ProxyRoute) ProxyCheck {
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	result := ProxyCheck{Route: r.ID, Code: "UPSTREAM_CONNECTION_REFUSED"}
	u, _ := url.Parse(r.Upstream.URL)
	dialer := net.Dialer{}
	conn, err := dialer.DialContext(ctx, "tcp", u.Host)
	if err != nil {
		if ctx.Err() != nil {
			result.Code = "UPSTREAM_TIMEOUT"
		}
		return result
	}
	defer conn.Close()
	// A dynamic Adminer port could have been allocated during the dial.
	// Recheck after pinning the connection and before sending any HTTP bytes.
	GlobalAdminer.mu.Lock()
	blocked := d.Config.checkAdminerLocked() != nil
	GlobalAdminer.mu.Unlock()
	if blocked {
		result.Code = "PROTECTED_TARGET"
		return result
	}
	result.Connected = true
	result.Code = "CONNECTED"
	h := d.Config.Health
	if h == nil || h.Route != r.ID {
		return result
	}
	// Pin the GET to the same vetted connection. Never use an environment
	// proxy, browser headers, redirects or a response body in diagnostics.
	client := http.Client{Transport: &http.Transport{
		DisableCompression: true, DisableKeepAlives: true,
		DialContext: func(context.Context, string, string) (net.Conn, error) { return conn, nil },
	}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.Upstream.URL+h.Path, nil)
	if err != nil {
		result.Code = "HEALTH_REQUEST_FAILED"
		return result
	}
	if r.Upstream.HostMode == "original" {
		req.Host = d.Primary
	}
	resp, err := client.Do(req)
	if err != nil {
		result.Code = "HEALTH_REQUEST_FAILED"
		if ctx.Err() != nil {
			result.Code = "UPSTREAM_TIMEOUT"
		}
		return result
	}
	defer resp.Body.Close()
	result.Status = resp.StatusCode
	if result.Status != h.Status {
		result.Code = "HEALTH_STATUS_MISMATCH"
		return result
	}
	if e := h.Expect; e != nil {
		data, err := io.ReadAll(io.LimitReader(resp.Body, 32769))
		var value any
		if err != nil || len(data) > 32768 || e.Type == "json" && (json.Unmarshal(data, &value) != nil || value != e.Value) || e.Type == "text" && string(data) != e.Value {
			result.Code = "HEALTH_BODY_MISMATCH"
			return result
		}
	}
	result.Code = "HEALTH_OK"
	return result
}

// ProxyCapabilitySummary quotes only public site guidance relevant to an
// independent app. Never attach the server manifest or management commands.
func ProxyCapabilitySummary() string {
	var entries []string
	for _, c := range aiDevelopmentCapabilities {
		switch c.ID {
		case "website.reverse-proxy", "website.ssl", "website.cdn-logging", "security.firewall", "observability.log-analysis":
			entries = append(entries, "### "+c.Need+"\n"+c.Capability+"\n"+c.Boundary)
		}
	}
	return strings.Join(entries, "\n\n")
}

// Prefer the root when present. With multiple subpaths there is no single base.
func (s ProxySite) publicAddresses() ([]string, string) {
	urls := []string{}
	base := ""
	for _, r := range s.Config.Routes {
		if r.Path == "/" || len(s.Config.Routes) == 1 {
			base = r.Path
			break
		}
	}

	ready := s.State == "active" && (!s.Config.HTTPS || s.Cert != "" && s.Expiry != nil && time.Now().Before(*s.Expiry))
	scheme := "http"
	if s.Config.HTTPS {
		scheme = "https"
	}
	if ready {
		origin := scheme + "://" + s.Primary
		if base != "" {
			urls = append(urls, origin+base)
		}
		for _, r := range s.Config.Routes {
			if r.Path != base {
				urls = append(urls, origin+r.Path)
			}
		}
	}
	return urls, base
}

func (s ProxySite) AccessInfo() map[string]any {
	urls, base := s.publicAddresses()
	public := ""
	if base != "" && len(urls) > 0 {
		public = urls[0]
	}
	opts := s.Config.Options
	if opts.Websocket == nil {
		enabled := true
		opts.Websocket = &enabled
	}
	instance := ""
	if s.Config.Application != nil {
		instance = s.Config.Application.Instance
	}
	return map[string]any{
		"schema_version": 1, "site_id": s.ID, "configuration_revision": s.Revision, "application_instance_id": instance,
		"public_url": public, "primary_domain": s.Primary, "aliases": s.Aliases, "base_path": base, "public_urls": urls,
		"entry_enabled": s.State == "active", "https_enabled": s.Cert != "", "redirect_http_to_https": s.Cert != "",
		"routes": s.Config.Routes, "proxy": struct {
			ProxyOptions
			SharedCache    bool `json:"shared_cache"`
			ForwardedProto bool `json:"forwarded_proto"`
			ForwardedHost  bool `json:"forwarded_host"`
		}{opts, false, true, true},
	}
}

// This probes the local listener only. DNS can point to a CDN or a different
// server, so never follow it with a privileged HTTP client.
func (s ProxySite) EntryCheck(parent context.Context) map[string]any {
	ctx, cancel := context.WithTimeout(parent, 4*time.Second)
	defer cancel()
	info := map[string]any{"entry": s.State, "tls": "not_configured", "dns": "unresolved", "source": "local"}
	if ips, err := net.DefaultResolver.LookupHost(ctx, s.Primary); err == nil && len(ips) > 0 {
		info["dns"] = "resolved"
	}
	if s.State != "active" {
		return info
	}
	if !s.Config.HTTPS {
		conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", "127.0.0.1:80")
		if err != nil {
			info["entry"] = "unreachable"
		} else {
			conn.Close()
		}
		return info
	}
	if strings.TrimSpace(s.Cert) == "" {
		info["tls"] = "pending"
		return info
	}
	dialer := tls.Dialer{Config: &tls.Config{ServerName: s.Primary, MinVersion: tls.VersionTLS12}}
	conn, err := dialer.DialContext(ctx, "tcp", "127.0.0.1:443")
	if err != nil {
		info["tls"] = "failed"
	} else {
		conn.Close()
		info["tls"] = "verified"
	}
	return info
}
