package executor

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

var proxySafeFile = regexp.MustCompile(`^/[A-Za-z0-9_/.-]+$`)

func renderProxyNginx(domains proxyDomains, c ProxyConfig, root, certDir string) (string, error) {
	return renderProxyServer(domains, c, root, certDir, "access_log off; error_log /dev/null;")
}
func renderProxyServer(domains proxyDomains, c ProxyConfig, root, certDir, access string) (string, error) {
	d, err := normalizeProxyDomains(domains)
	if err != nil {
		return "", err
	}
	if err = c.normalize(); err != nil {
		return "", err
	}
	if !proxySafeFile.MatchString(root) || certDir != "" && !proxySafeFile.MatchString(certDir) {
		return "", errors.New("验证或证书目录无效")
	}
	allowed := make([]string, 0, len(d.Aliases)+1)
	for _, name := range d.names() {
		allowed = append(allowed, strings.ReplaceAll(name, ".", "[.]"))
	}
	cdn, err := resolveProxyCDN(c.CDNGroupIDs, false)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	header := func(listen string) {
		fmt.Fprintf(&b, `server {
    listen %s;
    listen [::]:%s;
    server_name %s;
    if ($http_host !~* "^(?:%s)[.]?(:[0-9]+)?$") { return 444; }
    set $wpp_route "-";
    %s
    if ($wppanel_banned_ip) { return 444; }
`, listen, listen, strings.Join(d.names(), " "), strings.Join(allowed, "|"), access)
		if cdn.Enabled {
			if cdn.Compatible {
				b.WriteString("    set_real_ip_from 0.0.0.0/0;\n    set_real_ip_from ::/0;\n")
			} else {
				for _, network := range cdn.IPRanges {
					fmt.Fprintf(&b, "    set_real_ip_from %s;\n", network)
				}
			}
			fmt.Fprintf(&b, "    real_ip_header %s;\n    real_ip_recursive on;\n", cdn.HeaderName)
		}
	}
	header("80")
	fmt.Fprintf(&b, `    location ~ ^/\.well-known/acme-challenge/[A-Za-z0-9_-]+$ {
        root %s;
        default_type text/plain;
        try_files $uri =404;
    }
    location /.well-known/acme-challenge/ { return 404; }
`, root)
	if c.HTTPS {
		if certDir == "" {
			b.WriteString("    location / { return 503; }\n}\n")
			return b.String(), nil
		}
		b.WriteString("    location / { return 301 https://$host$request_uri; }\n}\n")
		header("443 ssl")
		fmt.Fprintf(&b, "    ssl_certificate %s;\n    ssl_certificate_key %s;\n", filepath.Join(certDir, "fullchain.pem"), filepath.Join(certDir, "privkey.pem"))
	}
	o := c.Options
	limit := "0"
	if o.MaxBodyMiB > 0 {
		limit = fmt.Sprintf("%dm", o.MaxBodyMiB)
	}
	on := func(v bool) string {
		if v {
			return "on"
		}
		return "off"
	}
	fmt.Fprintf(&b, `    client_max_body_size %s;
    proxy_http_version 1.1;
    proxy_cache off;
    proxy_intercept_errors off;
    proxy_redirect off;
    proxy_request_buffering %s;
    proxy_buffering %s;
    proxy_connect_timeout %ds;
    proxy_read_timeout %ds;
    proxy_send_timeout %ds;
`, limit, on(o.RequestBuffering), on(o.ResponseBuffering), o.Connect, o.Read, o.Send)
	if len(c.Routes) > 1 {
		b.WriteString(`    if ($request_uri ~* "^[^?]*(%2f|%5c|%2e|//|/\.\.?(/|[?]|$))") { return 400; }
`)
	}
	rootFound := false
	for _, r := range c.Routes {
		locations := []string{r.Path}
		if r.Path == "/" {
			rootFound = true
		} else {
			locations = append(locations, "= "+strings.TrimSuffix(r.Path, "/"))
		}
		for _, loc := range locations {
			host := "$http_host"
			if r.Upstream.HostMode == "upstream" {
				host = "$proxy_host"
			}
			target := r.Upstream.URL
			if r.Strip {
				target += "/"
			}
			fmt.Fprintf(&b, `    location %s {
        set $wpp_route "%s";
        proxy_set_header Host %s;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header X-Forwarded-Host $http_host;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header X-Forwarded-Port $server_port;
        proxy_set_header Forwarded "";
`, loc, r.ID, host)
			if o.Websocket == nil || *o.Websocket {
				b.WriteString(`        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $wpp_proxy_connection;
`)
			} else {
				b.WriteString("        proxy_set_header Connection \"\";\n")
			}
			fmt.Fprintf(&b, "        proxy_pass %s;\n    }\n", target)
		}
	}
	if !rootFound {
		b.WriteString("    location / { return 404; }\n")
	}
	b.WriteString("}\n")
	return b.String(), nil
}
