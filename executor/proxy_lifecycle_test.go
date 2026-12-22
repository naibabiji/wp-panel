package executor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/naibabiji/wp-panel/config"
	"github.com/naibabiji/wp-panel/database"
)

func setupProxyRuntime(t *testing.T) {
	t.Helper()
	root := setupSiteProvisioningConflictTest(t)
	config.AppConfig.Paths.Certificates = filepath.Join(root, "certs")
	if err := os.MkdirAll(config.AppConfig.Paths.NginxSitesEnabled, 0755); err != nil {
		t.Fatal(err)
	}
	oldBase, oldIssue, oldReload := proxyChallengeBase, proxyObtain, proxyReload
	t.Cleanup(func() { proxyChallengeBase, proxyObtain, proxyReload = oldBase, oldIssue, oldReload })
	proxyChallengeBase = filepath.Join(root, "challenge")
	oldLogRoot := proxyLogRoot
	proxyLogRoot = filepath.Join(root, "logs")
	t.Cleanup(func() { proxyLogRoot = oldLogRoot })
	proxyReload = func() error { return nil }
	proxyObtain = func(domain, aliases, root, dir string) (time.Time, error) {
		if _, err := os.Stat(root); err != nil {
			return time.Time{}, err
		}
		var extra []string
		if aliases != "" {
			extra = strings.Split(aliases, "\n")
		}
		return writePortableTemporaryCertificate(domain, extra, filepath.Join(dir, "fullchain.pem"), filepath.Join(dir, "privkey.pem"))
	}
}

func TestProxyLifecycle(t *testing.T) {
	setupProxyRuntime(t)
	draft := testProxyDraft()
	draft.Expires = "2028-01-02"
	draft.Config.HTTPS = true
	draft.Aliases = []string{"a.example.com"}
	s, err := applyProxyChange(&ProxyChange{Action: "create", Draft: draft})
	if err != nil || s.Source != "auto" || s.Expiry == nil || s.Expires != draft.Expires {
		t.Fatalf("create %+v %v", s, err)
	}
	first := s
	change := func(action string, d ProxyDraft) {
		t.Helper()
		s, err = applyProxyChange(&ProxyChange{Action: action, Draft: d, ID: s.ID, Revision: s.Revision})
		if err != nil {
			t.Fatal(action, err)
		}
	}
	check := func(target string) {
		t.Helper()
		data, err := os.ReadFile(s.confPath())
		if err != nil || !strings.Contains(string(data), target) || !strings.Contains(string(data), s.Cert) {
			t.Fatalf("published: %s err %v", data, err)
		}
	}
	check("18863")
	mustExec(t, database.GetDB(), `UPDATE proxy_sites SET previous_routes_json='[{"id":"legacy"}]'`)
	draft.Config.Routes[0].Upstream.URL = "http://127.0.0.1:18873"
	change("edit", draft)
	var history string
	if err := database.GetDB().QueryRow("SELECT previous_routes_json FROM proxy_sites WHERE id=?", s.ID).Scan(&history); err != nil || history != "[]" {
		t.Fatalf("history=%s err=%v", history, err)
	}
	if s.Cert != first.Cert {
		t.Fatal("certificate lost")
	}
	check("18873")
	if _, err = applyProxyChange(&ProxyChange{Action: "pause", ID: s.ID, Revision: first.Revision}); err == nil {
		t.Fatal("stale write")
	}
	renewed, failed := renewProxySites(time.Now().Add(31 * 24 * time.Hour))
	if len(renewed) != 1 || len(failed) != 0 {
		t.Fatal(renewed, failed)
	}
	s, err = GetProxySite(s.ID)
	if err != nil || s.Cert == first.Cert {
		t.Fatal("not renewed", err)
	}
	check("18873")
	if _, err = applyProxyChange(&ProxyChange{Action: "restore", ID: s.ID, Revision: s.Revision}); err == nil {
		t.Fatal("obsolete restore accepted")
	}
	check("18873")
	draft.Config.Routes[0].Upstream.URL = "http://127.0.0.1:18863"
	change("edit", draft)
	check("18863")
	change("pause", ProxyDraft{})
	if _, err = os.Stat(s.confPath()); !os.IsNotExist(err) {
		t.Fatal("still enabled")
	}
	if renewed, _ := renewProxySites(time.Now().Add(31 * 24 * time.Hour)); len(renewed) != 0 {
		t.Fatal("paused renewal")
	}
	change("enable", ProxyDraft{})
	check("18863")
	old := s
	draft.Primary = "changed.example.com"
	fail := true
	proxyReload = func() error {
		if fail {
			fail = false
			return errors.New("test failure")
		}
		return nil
	}
	if _, err := applyProxyChange(&ProxyChange{Action: "edit", ID: s.ID, Revision: s.Revision, Draft: draft}); err == nil {
		t.Fatal("expected rollback")
	}
	s, err = GetProxySite(s.ID)
	if err != nil || s.Primary != old.Primary || s.Revision != old.Revision {
		t.Fatal("database drift", err)
	}
	check("18863")
	change("edit", draft)
	check("changed.example.com")
	change("delete", ProxyDraft{})
	for _, p := range []string{s.root(), s.certBase(), s.confPath()} {
		if _, err = os.Stat(p); !os.IsNotExist(err) {
			t.Fatal(p)
		}
	}
	if _, err = GetProxySite(s.ID); err == nil {
		t.Fatal("still registered")
	}
}

func TestProxyACMEFailure(t *testing.T) {
	setupProxyRuntime(t)
	d := testProxyDraft()
	d.Config.HTTPS = true
	issue := proxyObtain
	proxyObtain = func(string, string, string, string) (time.Time, error) { return time.Time{}, errors.New("offline") }
	s, err := applyProxyChange(&ProxyChange{Action: "create", Draft: d})
	if err != nil || s.LastError == "" || s.AccessInfo()["public_url"] != "" {
		t.Fatalf("unexpected status %+v %v", s, err)
	}
	data, _ := os.ReadFile(s.confPath())
	if strings.Contains(string(data), "proxy_pass") || !strings.Contains(string(data), "return 503") {
		t.Fatal("insecure fallback")
	}
	proxyObtain = issue
	s, err = applyProxyChange(&ProxyChange{Action: "auto", ID: s.ID, Revision: s.Revision})
	if err != nil || s.Cert == "" {
		t.Fatal(err)
	}
}

const testManifest = `{"schema_version":1,"application":{"id":"player","name":"Player","instance_id":"local"},"upstream":{"url":"http://127.0.0.1:18863"},"health":{"path":"/api/health","expected_status":200,"expect":{"type":"json","value":true}}}`

func TestProxyRegister(t *testing.T) {
	setupSiteProvisioningConflictTest(t)
	r := registerApp(123, "register", []byte(testManifest))
	if !r.Success || r.Revision < 1 {
		t.Fatal(r)
	}
	if again := registerApp(123, "register", []byte(testManifest)); again != r {
		t.Fatal(again)
	}
	other := registerApp(124, "register", []byte(testManifest))
	if other.ID == r.ID || !other.Success {
		t.Fatal(other)
	}
	updated := registerApp(123, "register", []byte(strings.Replace(testManifest, "18863", "18873", 1)))
	if updated.Revision != r.Revision+1 || r.ID != updated.ID {
		t.Fatal(updated)
	}
	if registerApp(123, "unregister", withdrawPlayer(r.Revision)).Success {
		t.Fatal("stale withdrawal")
	}
	if !registerApp(123, "unregister", withdrawPlayer(updated.Revision)).Success {
		t.Fatal("withdrawal failed")
	}
	list, err := ProxyRegistrations()
	if err != nil || len(list) != 1 || list[0].UID != 124 {
		t.Fatal(list, err)
	}
	sites, err := ListProxySites()
	if err != nil || len(sites) != 0 {
		t.Fatal("registration published a site")
	}
	for _, bad := range []string{`"schema_version":1`, `"token":"secret"`, `"management":{"program":"/bin/sh"}`, `"routes":[]`} {
		if _, err = ParseProxyManifest([]byte("{" + bad + "," + testManifest[1:])); err == nil {
			t.Fatal(bad)
		}
	}
}

func TestProxyHealthCheck(t *testing.T) {
	setupSiteProvisioningConflictTest(t)
	v, err := ParseProxyManifest([]byte(testManifest))
	if err != nil {
		t.Fatal(err)
	}
	d := testProxyDraft()
	d.Config = v.Config
	for _, b := range []string{"true", "false", "redirect"} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Host != d.Primary || r.URL.Path != "/api/health" || r.Header.Get("Cookie") != "" {
				t.Error("invalid probe")
			}
			if b == "redirect" {
				http.Redirect(w, r, "/should-not-follow", 302)
				return
			}
			io.WriteString(w, b)
		}))
		d.Config.Routes[0].Upstream.URL = srv.URL
		checks, err := CheckProxy(context.Background(), d)
		srv.Close()
		if err != nil || len(checks) != 1 || checks[0].Code != map[string]string{"true": "HEALTH_OK", "false": "HEALTH_BODY_MISMATCH", "redirect": "HEALTH_STATUS_MISMATCH"}[b] {
			t.Fatal(err, checks)
		}
	}
}

func TestProxyRegistrationSocket(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux peer credentials required")
	}
	setupSiteProvisioningConflictTest(t)
	sock := filepath.Join(t.TempDir(), "register")
	ln, err := startRegistration(sock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	c, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(4 * time.Second))
	if _, err = c.Write(append([]byte{1}, testManifest...)); err != nil {
		t.Fatal(err)
	}
	c.(*net.UnixConn).CloseWrite()
	var result registrationResult
	if err = json.NewDecoder(c).Decode(&result); err != nil || !result.Success {
		t.Fatal(err, result)
	}
	var uid int
	if err = database.GetDB().QueryRow("SELECT peer_uid FROM app_registrations WHERE id=?", result.ID).Scan(&uid); err != nil || uid != os.Getuid() {
		t.Fatal(uid, err)
	}
}

func TestProxyManualCertificateAndFailure(t *testing.T) {
	setupProxyRuntime(t)
	draft := testProxyDraft()
	s, err := applyProxyChange(&ProxyChange{Action: "create", Draft: draft})
	if err != nil {
		t.Fatal(err)
	}
	p := ProxyChange{ID: s.ID, Revision: s.Revision, Action: "manual", Certificate: "invalid", Key: "invalid"}
	if _, err = applyProxyChange(&p); err == nil {
		t.Fatal("accepted invalid certificate")
	}
	unchanged, err := GetProxySite(s.ID)
	if err != nil || unchanged.Revision != s.Revision || unchanged.Config.HTTPS {
		t.Fatal(err)
	}
	base := t.TempDir()
	cert, key := filepath.Join(base, "cert"), filepath.Join(base, "key")
	if _, err = writePortableTemporaryCertificate(s.Primary, nil, cert, key); err != nil {
		t.Fatal(err)
	}
	pem, _ := os.ReadFile(cert)
	secret, _ := os.ReadFile(key)
	p.Certificate = string(pem)
	p.Key = string(secret)
	result := executeProxyChange(&p)
	if !result.Success || p.Key != "" || p.Certificate != "" {
		t.Fatal("manual installation or cleanup failed")
	}
	installed := result.Data.(ProxySite)
	if installed.Source != "manual" || installed.Cert == "" {
		t.Fatal("manual certificate not active")
	}
	resultJSON, _ := json.Marshal(installed)
	if strings.Contains(string(resultJSON), "PRIVATE KEY") || strings.Contains(string(resultJSON), base) {
		t.Fatal("certificate data disclosed")
	}
	if renewed, _ := renewProxySites(time.Now().Add(365 * 24 * time.Hour)); len(renewed) != 0 {
		t.Fatal("manual certificate renewed")
	}
}

func TestProxyInitialReloadFailureAndAdminer(t *testing.T) {
	setupProxyRuntime(t)
	d := testProxyDraft()
	d.Config.HTTPS = true
	proxyReload = func() error { return errors.New("injected") }
	if _, err := applyProxyChange(&ProxyChange{Action: "create", Draft: d}); err == nil {
		t.Fatal("expected error")
	}
	if sites, err := ListProxySites(); err != nil || len(sites) != 0 {
		t.Fatal("unexpected reservation", sites, err)
	}
	proxyReload = func() error { return nil }
	backend, _ := url.Parse(d.Config.Routes[0].Upstream.URL)
	GlobalAdminer.mu.Lock()
	GlobalAdminer.instances[12345] = &adminerInstance{backend: backend}
	GlobalAdminer.mu.Unlock()
	defer func() { GlobalAdminer.mu.Lock(); delete(GlobalAdminer.instances, 12345); GlobalAdminer.mu.Unlock() }()
	if _, err := applyProxyChange(&ProxyChange{Action: "create", Draft: d}); err == nil {
		t.Fatal("Adminer was exposed")
	}
	if _, err := CheckProxy(context.Background(), d); err == nil {
		t.Fatal("Adminer probe not blocked")
	}
}

func TestProxyDraftWireFormat(t *testing.T) {
	setupProxyRuntime(t)
	var p ProxyChange
	if err := DecodeProxyJSON([]byte(`{"action":"create","draft":{"domain":"music.example.com","aliases":[],"config":{"https":false,"routes":[{"id":"root","path":"/","upstream":{"url":"http://127.0.0.1:18863"}}]}}}`), &p); err != nil {
		t.Fatal(err)
	}
	s, err := applyProxyChange(&p)
	if err != nil || s.Primary != "music.example.com" {
		t.Fatal(err)
	}
	data, _ := json.Marshal(s)
	if !strings.Contains(string(data), `"aliases":[]`) || !strings.Contains(string(data), `"domain":"music.example.com"`) {
		t.Fatal(string(data))
	}
}

func withdrawPlayer(revision int64) []byte {
	return []byte(fmt.Sprintf(`{"app_id":"player","instance_id":"local","revision":%d}`, revision))
}

func TestProxyRegistrationQuota(t *testing.T) {
	setupSiteProvisioningConflictTest(t)
	db := database.GetDB()
	old := registerApp(1, "register", []byte(testManifest))
	if !old.Success {
		t.Fatal(old)
	}
	if _, err := db.Exec(`WITH RECURSIVE seq(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM seq WHERE i<511)
	INSERT INTO app_registrations(id,peer_uid,app_id,instance_id,manifest_json)
	SELECT 'r'||i,1+(i/128),'player','i'||i,'{}' FROM seq`); err != nil {
		t.Fatal(err)
	}
	reg := func(uid uint32, instance string) registrationResult {
		return registerApp(uid, "register", []byte(strings.Replace(testManifest, "local", instance, 1)))
	}
	if reg(1, "local") != old || reg(5, "new").Code != "REGISTRATION_LIMIT" {
		t.Fatal("total quota")
	}
	for range 2 {
		if !registerApp(1, "unregister", withdrawPlayer(old.Revision)).Success {
			t.Fatal("withdraw")
		}
	}
	if reg(2, "more").Code != "REGISTRATION_LIMIT" || !reg(1, "new").Success {
		t.Fatal("uid quota")
	}
	if reg(1, "local").Code != "REGISTRATION_LIMIT" {
		t.Fatal("reactivation over quota")
	}
	if _, err := db.Exec("DELETE FROM app_registrations WHERE id='r1'"); err != nil {
		t.Fatal(err)
	}
	fresh := reg(1, "local")
	if !fresh.Success || fresh.ID == old.ID || registerApp(1, "unregister", withdrawPlayer(old.Revision)).Success {
		t.Fatal("stale receipt", fresh)
	}
	var n int
	if err := db.QueryRow("SELECT count(*) FROM app_registrations").Scan(&n); err != nil || n != 512 {
		t.Fatal(n, err)
	}
}

func TestProxyRemoveCandidate(t *testing.T) {
	setupProxyRuntime(t)
	original := registerApp(123, "register", []byte(testManifest))
	other := registerApp(124, "register", []byte(testManifest))
	draft := testProxyDraft()
	preview, err := ParseProxyManifest([]byte(testManifest))
	if err != nil {
		t.Fatal(err)
	}
	draft.Config = preview.Config
	site, err := applyProxyChange(&ProxyChange{Action: "create", Draft: draft})
	if err != nil {
		t.Fatal(err)
	}
	updated := registerApp(123, "register", []byte(strings.Replace(testManifest, "18863", "18873", 1)))
	if !updated.Success || !other.Success || !original.Success {
		t.Fatal("registration failed")
	}
	check := func(r registrationResult, want bool) {
		t.Helper()
		if ok, err := RemoveProxyRegistration(r.ID, r.Revision); err != nil || ok != want {
			t.Fatal(r, ok, err)
		}
	}
	check(original, false)
	check(updated, true)
	check(updated, false)
	list, err := ProxyRegistrations()
	if err != nil || len(list) != 1 || list[0].ID != other.ID {
		t.Fatal(list, err)
	}
	fresh := registerApp(123, "register", []byte(testManifest))
	if !fresh.Success || fresh.ID == original.ID {
		t.Fatal(fresh)
	}
	check(original, false)
	saved, err := GetProxySite(site.ID)
	if err != nil || saved.Revision != site.Revision || saved.Config.Routes[0].Upstream.URL != "http://127.0.0.1:18863" {
		t.Fatal(saved, err)
	}
	if _, err = os.Stat(site.confPath()); err != nil {
		t.Fatal(err)
	}
}

func TestProxyPublicAddresses(t *testing.T) {
	setupProxyRuntime(t)
	d := testProxyDraft()
	d.Config.Routes[0].Path = "/music/"
	d.Config.HTTPS = true
	s, err := applyProxyChange(&ProxyChange{Action: "create", Draft: d})
	if err != nil {
		t.Fatal(err)
	}
	const origin = "https://music.example.com"
	check := func(base, primary, all string) {
		t.Helper()
		info := s.AccessInfo()
		if info["base_path"] != base || info["public_url"] != primary || strings.Join(info["public_urls"].([]string), ",") != all || strings.Join(s.PublicURLs, ",") != all {
			t.Fatalf("detail=%v handoff=%v", s.PublicURLs, info)
		}
	}
	check("/music/", origin+"/music/", origin+"/music/")
	edit := func() {
		t.Helper()
		s, err = applyProxyChange(&ProxyChange{Action: "edit", Draft: d, ID: s.ID, Revision: s.Revision})
		if err != nil {
			t.Fatal(err)
		}
	}
	d.Config.Routes = append(d.Config.Routes, ProxyRoute{ID: "tools", Path: "/tools/", Strip: true, Upstream: ProxyTarget{URL: "http://127.0.0.1:18873"}})
	edit()
	check("", "", origin+"/music/,"+origin+"/tools/")
	d.Config.Routes[1].Strip = false
	d.Config.Routes[1].Path = "/"
	edit()
	check("/", origin+"/", origin+"/,"+origin+"/music/")
	s, err = applyProxyChange(&ProxyChange{Action: "pause", ID: s.ID, Revision: s.Revision})
	if err != nil {
		t.Fatal(err)
	}
	check("/", "", "")
}
