package executor

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/naibabiji/wp-panel/config"
	"github.com/naibabiji/wp-panel/database"
)

func testProxyDraft() ProxyDraft {
	return ProxyDraft{proxyDomains: proxyDomains{Primary: "music.example.com"}, Config: ProxyConfig{Routes: []ProxyRoute{{ID: "app", Path: "/", Upstream: ProxyTarget{URL: "http://127.0.0.1:18863"}}}}}
}

func TestProxyConfig(t *testing.T) {
	setupSiteProvisioningConflictTest(t)
	config.AppConfig.Panel.Port = 18888
	config.AppConfig.Panel.TLSPort = 18889
	for _, u := range []string{"http://localhost:1234", "https://127.0.0.1:9443", "http://127.0.0.1:0", "http://127.0.0.1:65536", "http://127.0.0.1:99999", "http://127.0.0.1:80", "http://[::1]:443", "http://127.0.0.1:18888", "http://[::1]:18889", "http://127.0.0.1:1234/?x", "http://127.0.0.1:1234;"} {
		if validateProxyTarget(ProxyTarget{URL: u}) == nil {
			t.Fatal(u)
		}
	}
	for _, u := range []string{"http://127.0.0.1:1", "http://[::1]:65535/"} {
		if err := validateProxyTarget(ProxyTarget{URL: u}); err != nil {
			t.Fatal(err)
		}
	}
	d := testProxyDraft()
	s, err := renderProxyNginx(d.proxyDomains, d.Config, "/tmp/verify", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"proxy_cache off", "proxy_buffering off", "proxy_request_buffering off", "client_max_body_size 0", "access_log off", "error_log /dev/null", "proxy_set_header Host $http_host"} {
		if !strings.Contains(s, want) {
			t.Fatal(want)
		}
	}
	for _, bad := range []string{"php", "limit_req", "fastcgi", "wppanel_combined", "default_server"} {
		if strings.Contains(s, bad) {
			t.Fatal(bad)
		}
	}
}

// Opt in with a local binary. Never load the machine's nginx.conf or bind public ports.
func TestProxyLiveNginx(t *testing.T) {
	bin := os.Getenv("WPP_TEST_NGINX")
	if bin == "" {
		t.Skip("set WPP_TEST_NGINX to an isolated nginx binary")
	}
	setupSiteProvisioningConflictTest(t)
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ip" {
			fmt.Fprint(w, r.Header.Get("X-Real-IP"), " ", r.Header.Get("X-Forwarded-For"))
			return
		}
		if r.URL.Path == "/upload" {
			n, e := io.Copy(io.Discard, r.Body)
			if e != nil {
				http.Error(w, "read", 400)
				return
			}
			fmt.Fprint(w, n)
			return
		}
		if r.URL.Path == "/private" {
			w.Header().Set("X-Yitai-Account", r.Header.Get("X-Yitai-Account"))
			w.Header().Set("Set-Cookie", r.Header.Get("Cookie")+"; Secure; HttpOnly")
			w.WriteHeader(401)
			fmt.Fprint(w, r.Method, " ", r.Header.Get("Authorization"))
			return
		}
		if r.URL.Path == "/song" {
			http.ServeContent(w, r, "song.mp3", time.Time{}, strings.NewReader("0123456789"))
			return
		}
		if r.URL.Path == "/stream" {
			fmt.Fprint(w, "first")
			w.(http.Flusher).Flush()
			time.Sleep(time.Second)
			fmt.Fprint(w, "last")
			return
		}
		if r.URL.Path == "/ws" {
			conn, _, _ := w.(http.Hijacker).Hijack()
			defer conn.Close()
			fmt.Fprint(conn, "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n")
			io.CopyN(conn, conn, 3)
			return
		}
		fmt.Fprint(w, r.Host, " ", r.RequestURI, " ", r.Header.Get("X-Forwarded-For"), " ", r.Header.Get("X-Yitai"), " ", r.Header.Get("Cookie"))
	}))
	defer origin.Close()
	root := t.TempDir()
	if err := (&webrootProvider{webroot: root}).Present("music.example.com", "token", "proof"); err != nil {
		t.Fatal(err)
	}
	d := testProxyDraft()
	d.Config.Routes[0].Upstream.URL = origin.URL
	d.Config.Routes = append(d.Config.Routes, ProxyRoute{"api", "/api/", true, ProxyTarget{URL: origin.URL}})
	oldLogs := proxyLogRoot
	proxyLogRoot = filepath.Join(root, "logs")
	t.Cleanup(func() { proxyLogRoot = oldLogs })
	site := ProxySite{ID: "proxy-11111111-1111-1111-1111-111111111111", ProxyDraft: d, State: "active"}
	site.Config.LogMode = "detail"
	site.Config.ErrorLog = true
	format, access, err := site.logDirectives()
	if err != nil {
		t.Fatal(err)
	}
	content, err := renderProxyServer(d.proxyDomains, d.Config, root, "", access)
	content = format + content
	if err != nil {
		t.Fatal(err)
	}
	limited := d.Config
	limited.Options.MaxBodyMiB = 1
	extra, err := renderProxyNginx(proxyDomains{Primary: "limited.example.com"}, limited, root, "")
	if err != nil {
		t.Fatal(err)
	}
	content += extra
	compat, _, strict := proxyCDNFixture(t)
	for host, id := range map[string]int{"compat.example.com": compat, "strict.example.com": strict} {
		c := d.Config
		c.CDNGroupIDs = []int{id}
		v, e := renderProxyNginx(proxyDomains{Primary: host}, c, root, "")
		if e != nil {
			t.Fatal(e)
		}
		content += v
	}
	// Treat loopback as a CDN peer only inside this isolated configuration.
	if _, err := database.GetDB().Exec("UPDATE cdn_realip_groups SET ip_ranges='127.0.0.1/32' WHERE id=?", strict); err != nil {
		t.Fatal(err)
	}
	trusted := d.Config
	trusted.CDNGroupIDs = []int{strict}
	block, err := renderProxyNginx(proxyDomains{Primary: "trusted.example.com"}, trusted, root, "")
	if err != nil {
		t.Fatal(err)
	}
	content += block
	// Verify the ordinary-site log formats with real Nginx, isolated from host configuration.
	content += `server {
 listen 80;
 server_name logs.example.org;
 access_log basic.log wppanel_basic if=$wp_hc_loggable;
 access_log full.log wppanel_combined if=$wp_hc_loggable;
 access_log security.log wppanel_combined if=$wp_access_security;
 location / { return 404; }
 location /ok { return 200 "test"; }
 }`
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	conf := `daemon off; master_process off; error_log stderr; pid nginx.pid;
 events {} http { access_log off; client_body_temp_path body; proxy_temp_path proxy; fastcgi_temp_path fastcgi; scgi_temp_path scgi; uwsgi_temp_path uwsgi;
 geo $wppanel_banned_ip {default 0;}
 ` + renderCloudflareRealIPConfig([]string{"127.0.0.1/32"}) + nginxAccessLogConfig + nginxProxyMap + nginxDefaultServers + content + "}"
	conf = strings.ReplaceAll(conf, "listen 80", "listen "+addr)
	conf = strings.ReplaceAll(conf, "listen [::]:80;", "")
	conf = strings.ReplaceAll(conf, "listen [::]:80 default_server;", "")
	conf = strings.ReplaceAll(conf, "listen 443 ssl default_server;", "listen unix:"+filepath.Join(root, "tls.sock")+" ssl default_server;")
	conf = strings.ReplaceAll(conf, "listen [::]:443 ssl default_server;", "")
	if err = os.WriteFile(filepath.Join(root, "nginx.conf"), []byte(conf), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "-p", root+"/", "-c", "nginx.conf", "-e", "stderr")
	cmd.Stderr = os.Stderr
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		if err := cmd.Wait(); t.Failed() {
			t.Logf("isolated nginx exit: %v", err)
		}
	}()
	client := &http.Client{Transport: &http.Transport{ResponseHeaderTimeout: 3 * time.Second, DisableKeepAlives: true}}
	request := func(uri, host string) (*http.Response, error) {
		req, e := http.NewRequest("GET", "http://"+addr+uri, nil)
		if e != nil {
			t.Fatal(e)
		}
		req.Host = host
		req.Header.Set("X-Forwarded-For", "192.0.2.1")
		if uri == "/ip" {
			req.Header.Set("CF-Connecting-IP", "203.0.113.8")
		}
		req.Header.Set("X-Yitai", "ok")
		req.Header.Set("Cookie", "user=1")
		if uri == "/song" {
			req.Header.Set("Range", "bytes=2-4")
		}
		if uri == "/ws" {
			req.Header.Set("Upgrade", "websocket")
			req.Header.Set("Connection", "Upgrade")
		}
		return client.Do(req)
	}
	// A listening socket alone does not prove the worker is serving this config.
	for deadline := time.Now().Add(3 * time.Second); ; {
		resp, e := request("/.well-known/acme-challenge/token", d.Primary)
		if e == nil {
			body, readErr := io.ReadAll(resp.Body)
			resp.Body.Close()
			if readErr != nil || string(body) != "proof" {
				t.Fatalf("nginx readiness: %q %v", body, readErr)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("nginx not ready: %v", e)
		}
		time.Sleep(20 * time.Millisecond)
	}
	for _, uri := range []string{"/ok", "/missing?nonce=PRIVATE"} {
		resp, e := request(uri, "logs.example.org")
		if e != nil {
			t.Fatal(e)
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}
	for _, name := range []string{"basic.log", "full.log", "security.log"} {
		raw, e := os.ReadFile(filepath.Join(root, name))
		if e != nil {
			t.Fatal(e)
		}
		lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
		want := 2
		if name == "security.log" {
			want = 1
		}
		if len(lines) != want || strings.Contains(string(raw), "PRIVATE") != (name != "basic.log") {
			t.Fatal(name, string(raw))
		}
		for _, line := range lines {
			record, ok := parseAccess(line)
			if !ok || record.Duration < 0 || (record.IP == "") != (name == "basic.log") {
				t.Fatal(name, line)
			}
		}
	}
	for _, host := range []string{"unknown.example.com", "127.0.0.1"} {
		if resp, e := request("/", host); e == nil {
			resp.Body.Close()
			t.Fatal("unexpected fallback", host)
		} else if !errors.Is(e, io.EOF) {
			t.Fatalf("expected 444 connection close for %s: %v", host, e)
		}
	}
	for host, ip := range map[string]string{"compat.example.com": "192.0.2.1", "strict.example.com": "127.0.0.1", "trusted.example.com": "192.0.2.1", d.Primary: "203.0.113.8"} {
		r, e := request("/ip", host)
		if e != nil {
			t.Fatal(e)
		}
		body, e := io.ReadAll(r.Body)
		r.Body.Close()
		if e != nil || string(body) != ip+" "+ip {
			t.Fatalf("%s: %q %v", host, body, e)
		}
	}
	for uri, want := range map[string]string{"/api": "/", "/api/one?a=b": "/one?a=b", "/apix": "/apix", "/test%20x?z=3": "/test%20x?z=3", "/song": "234"} {
		resp, e := request(uri, d.Primary)
		if e != nil {
			t.Fatal(e)
		}
		data, e := io.ReadAll(resp.Body)
		resp.Body.Close()
		if uri == "/song" {
			if resp.StatusCode != 206 || resp.Header.Get("Content-Range") != "bytes 2-4/10" {
				t.Fatal(resp.Status)
			}
		} else {
			want = d.Primary + " " + want + " 127.0.0.1 ok user=1"
		}
		if e != nil || string(data) != want {
			t.Fatalf("%s got %s want %s err=%v", uri, data, want, e)
		}
	}
	for host, want := range map[string]int{d.Primary: 200, "limited.example.com": 413} {
		req, _ := http.NewRequest("POST", "http://"+addr+"/upload", strings.NewReader(strings.Repeat("x", 1048577)))
		req.Host = host
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != want || want == 200 && string(data) != "1048577" {
			t.Fatalf("upload %s %d %s", host, resp.StatusCode, data)
		}
	}
	for _, user := range []string{"alice", "bob"} {
		req, _ := http.NewRequest("PROPFIND", "http://"+addr+"/private", nil)
		req.Host = d.Primary
		req.Header.Set("X-Yitai-Account", user)
		req.Header.Set("Cookie", "id="+user)
		req.Header.Set("Authorization", "Bearer "+user)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 401 || string(data) != "PROPFIND Bearer "+user || resp.Header.Get("X-Yitai-Account") != user || resp.Header.Get("Set-Cookie") != "id="+user+"; Secure; HttpOnly" {
			t.Fatal("response isolation", user)
		}
	}
	start := time.Now()
	resp, e := request("/stream", d.Primary)
	if e != nil {
		t.Fatal(e)
	}
	first := make([]byte, 5)
	_, e = io.ReadFull(resp.Body, first)
	resp.Body.Close()
	if e != nil || string(first) != "first" || time.Since(start) > 800*time.Millisecond {
		t.Fatal("buffered stream")
	}
	resp, e = request("/ws", d.Primary)
	if e != nil || resp.StatusCode != 101 {
		t.Fatalf("upgrade: %v %v", resp, e)
	}
	conn := resp.Body.(io.ReadWriteCloser)
	if _, err = conn.Write([]byte("abc")); err != nil {
		t.Fatal(err)
	}
	if _, err = io.ReadFull(conn, first[:3]); err != nil || string(first[:3]) != "abc" {
		t.Fatal("websocket echo", err)
	}
	conn.Close()
	resp, e = request("/api/track?token=PRIVATE_QUERY", d.Primary)
	if e != nil {
		t.Fatal(e)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	dir, _ := site.logDirectory()
	raw, err := os.ReadFile(filepath.Join(dir, "access.log"))
	if err != nil || strings.Contains(string(raw), "PRIVATE_QUERY") || strings.Contains(string(raw), "user=1") || !strings.Contains(string(raw), `"path":"/api/track"`) {
		t.Fatalf("log %s err=%v", raw, err)
	}
	report, err := analyzeTestLogs(t, site, time.Now().Add(-time.Hour), time.Now().Add(time.Minute))
	if err != nil || report.AccessRequests < 3 || report.Timing.WithIP < 3 || report.Timing.Missed != 0 || len(report.Timing.Latency) == 0 {
		t.Fatalf("report=%+v %v", report, err)
	}
	origin.Close()
	resp, e = request("/missing?token=PRIVATE_ERROR", d.Primary)
	if e != nil {
		t.Fatal(e)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	errRaw, e := os.ReadFile(filepath.Join(dir, "error.log"))
	if e != nil || !strings.Contains(string(errRaw), "PRIVATE_ERROR") {
		t.Fatal("native error log missing", e)
	}
	report, e = analyzeTestLogs(t, site, time.Now().Add(-time.Hour), time.Now().Add(time.Minute))
	if e != nil || report.FilesScanned != 2 || report.Timing.Missed != 0 || report.NginxErrorCount == 0 || strings.Contains(strings.Join(report.Samples, ""), "PRIVATE_ERROR") {
		t.Fatal("native errors must be counted without raw samples", e)
	}
	resp, e = request("/.well-known/acme-challenge/token", d.Primary)
	if e != nil {
		t.Fatal(e)
	}
	data, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(data) != "proof" {
		t.Fatalf("offline ACME %s", data)
	}
}

func proxyCDNFixture(t *testing.T) (int, int, int) {
	t.Helper()
	db := database.GetDB()
	var compat, cf int
	if err := db.QueryRow("SELECT id FROM cdn_realip_groups WHERE provider='compatible'").Scan(&compat); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT id FROM cdn_realip_groups WHERE provider='cloudflare'").Scan(&cf); err != nil {
		t.Fatal(err)
	}
	r, err := db.Exec(`INSERT INTO cdn_realip_groups (name,provider,header_name,ip_ranges,builtin,enabled,description) VALUES ('Proxy strict','custom','X-Forwarded-For','192.0.2.0/24',0,1,'')`)
	if err != nil {
		t.Fatal(err)
	}
	id, err := r.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return compat, cf, int(id)
}

func TestProxyCDN(t *testing.T) {
	setupProxyRuntime(t)
	compat, cf, strict := proxyCDNFixture(t)
	for _, ids := range [][]int{{cf}, {strict, compat}, {-1}, {strict, strict}, {99999}} {
		if _, err := resolveProxyCDN(ids, true); err == nil {
			t.Fatal("accepted", ids)
		}
	}
	for _, key := range []string{"cdn_realip_group_ids", "cdn_realip_enabled"} {
		if _, err := ParseProxyManifest([]byte(`{"` + key + `":[1],` + testManifest[1:])); err == nil {
			t.Fatal("manifest chose trust")
		}
	}
	d := testProxyDraft()
	d.Config.CDNGroupIDs = []int{compat}
	d.Config.HTTPS = true
	s, err := applyProxyChange(&ProxyChange{Action: "create", Draft: d})
	if err != nil {
		t.Fatal(err)
	}
	check := func(want string, count int) {
		t.Helper()
		b, e := os.ReadFile(s.confPath())
		if e != nil || strings.Count(string(b), want) != count {
			t.Fatalf("%v want %q x%d: %s", e, want, count, b)
		}
	}
	check("set_real_ip_from 0.0.0.0/0;", 2)
	check("set_real_ip_from ::/0;", 2)
	check("real_ip_header X-Forwarded-For;", 2)
	d.Config.CDNGroupIDs = []int{strict}
	s, err = applyProxyChange(&ProxyChange{Action: "edit", ID: s.ID, Revision: s.Revision, Draft: d})
	if err != nil {
		t.Fatal(err)
	}
	check("set_real_ip_from 192.0.2.0/24;", 2)
	check("0.0.0.0/0", 0)
	for _, q := range []string{"UPDATE cdn_realip_groups SET enabled=0 WHERE id=?", "UPDATE cdn_realip_groups SET enabled=1,ip_ranges='203.0.113.0/24' WHERE id=?", "DELETE FROM cdn_realip_groups WHERE id=?"} {
		if _, err := database.GetDB().Exec(q, strict); err != nil {
			t.Fatal(err)
		}
		if err := regenerateProxy(s.ID); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(q, "enabled=1") {
			check("set_real_ip_from 203.0.113.0/24;", 2)
		} else {
			check("set_real_ip_from", 0)
			draft := testProxyDraft()
			draft.Config.CDNGroupIDs = []int{compat}
			draft.Config.LogMode = "off"
			draft.Config.LogRetentionDays = 3
			s, err = applyProxyChange(&ProxyChange{Action: "logs", ID: s.ID, Revision: s.Revision, Draft: draft})
			if err != nil || len(s.Config.CDNGroupIDs) != 1 || s.Config.CDNGroupIDs[0] != strict || s.Config.LogRetentionDays != 3 || !s.Config.HTTPS {
				t.Fatal("log-only update changed site", err)
			}
			check("set_real_ip_from", 0)
			check("access_log off;", 2)
		}
	}
}
