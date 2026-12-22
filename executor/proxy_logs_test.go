package executor

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/naibabiji/wp-panel/database"
	"github.com/naibabiji/wp-panel/models"
)

func TestProxyLogPolicy(t *testing.T) {
	setupProxyRuntime(t)
	d := testProxyDraft()
	s, err := applyProxyChange(&ProxyChange{Action: "create", Draft: d})
	if err != nil {
		t.Fatal(err)
	}
	dir, _ := s.logDirectory()
	source, err := os.ReadFile(s.confPath())
	if err != nil || !bytes.Contains(source, []byte(dir+"/access.log")) {
		t.Fatal(err, string(source))
	}
	for _, bad := range []string{"$request_uri", "$http_cookie", "$http_authorization", "$http_user_agent", "$remote_addr", "$uri"} {
		if bytes.Contains(bytes.SplitN(source, []byte("\n"), 2)[0], []byte(bad)) {
			t.Fatal(bad)
		}
	}
	d.Config.LogMode = "unknown"
	if d.Normalize() == nil {
		t.Fatal("unknown mode")
	}
	d.Config.LogMode = "off"
	s, err = applyProxyChange(&ProxyChange{Action: "edit", Draft: d, ID: s.ID, Revision: s.Revision})
	if err != nil {
		t.Fatal(err)
	}
	source, err = os.ReadFile(s.confPath())
	if err != nil || !bytes.Contains(source, []byte("access_log off;")) {
		t.Fatal(err)
	}
	if _, err = applyProxyChange(&ProxyChange{Action: "delete", ID: s.ID, Revision: s.Revision}); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("logs survived deletion")
	}
}

func TestProxyReportPrivacy(t *testing.T) {
	setupProxyRuntime(t)
	s, err := applyProxyChange(&ProxyChange{Action: "create", Draft: testProxyDraft()})
	if err != nil {
		t.Fatal(err)
	}
	dir, _ := s.logDirectory()
	now := time.Now().Truncate(time.Second)
	rec := accessRecord{Time: now, Status: 499, IP: "2001:db8::55", Path: "/private/ABC", UA: "private agent", Bytes: 120, Response: "0.1, 2.3", Connect: "0.07", Upstream: "502, 200", Route: "private-route"}
	b, _ := json.Marshal(rec)
	if err = os.WriteFile(filepath.Join(dir, "access.log"), append(b, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	z.Write(append(b, '\n'))
	z.Write([]byte("invalid\n"))
	rec.Time = now.Add(-8 * 24 * time.Hour)
	json.NewEncoder(z).Encode(rec)
	z.Close()
	if err = os.WriteFile(filepath.Join(dir, "access.log-20261219000000.gz"), buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	r, e := analyzeTestLogs(t, s, now.Add(-time.Hour), now)
	if e != nil || r.AccessRequests != 2 || r.Timing.Bytes != 240 || r.Timing.Missed != 1 || r.FilesScanned != 2 || r.UniqueIPs != 1 || r.Timing.Slow[0].Count != 2 || r.Timing.Upstream[0].Name != "200" {
		t.Fatal(r, e)
	}
	_, prompt, e := BuildLogAnalysisPrompt(r)
	if e != nil || strings.Contains(prompt, "private") || strings.Contains(prompt, rec.IP) || strings.Contains(prompt, "203.0.113.6") {
		t.Fatal(prompt, e)
	}
	if r.TopPaths[0].Name != rec.Path {
		t.Fatal("prompt changed local report")
	}
}
func TestProxyLogrotate(t *testing.T) {
	if _, e := exec.LookPath("logrotate"); e != nil {
		t.Skip("logrotate missing")
	}
	setupProxyRuntime(t)
	s, e := applyProxyChange(&ProxyChange{Action: "create", Draft: testProxyDraft()})
	if e != nil {
		t.Fatal(e)
	}
	dir, _ := s.logDirectory()
	src := filepath.Join(dir, "access.log")
	f, e := os.Create(src)
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now().Truncate(time.Second)
	if err := json.NewEncoder(f).Encode(accessRecord{Time: now, Status: 200, Route: "root"}); err != nil {
		t.Fatal(err)
	}
	padding := append(bytes.Repeat([]byte{' '}, 512<<10), '\n')
	for i := 0; i < 66; i++ {
		if _, err := f.Write(padding); err != nil {
			t.Fatal(err)
		}
	}
	f.Close()
	done := make(chan error, 1)
	go func() { done <- rotateSiteLogs(now) }()
	report, err := analyzeTestLogs(t, s, now.Add(-time.Hour), now)
	if e = <-done; e != nil {
		t.Fatal(e)
	}
	if err != nil || report.AccessRequests != 1 {
		t.Fatal("inconsistent report during rotation", report.AccessRequests, err)
	}
	info, e := os.Stat(src)
	if e != nil || info.Size() != 0 {
		t.Fatal("rotation failed", e)
	}
	files, _ := filepath.Glob(src + "-*.gz")
	if len(files) != 1 {
		t.Fatal(files)
	}
}

func TestProxyRetentionAndIsolation(t *testing.T) {
	setupProxyRuntime(t)
	d := testProxyDraft()
	d.Config.LogRetentionDays = 366
	if d.Normalize() == nil {
		t.Fatal("invalid retention")
	}
	d.Config.LogRetentionDays = 2
	site, err := applyProxyChange(&ProxyChange{Action: "create", Draft: d})
	if err != nil {
		t.Fatal(err)
	}
	dir, err := site.ProxyLogDirectory()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, name := range []string{"access.log-20260101000000.gz", "error.log-20260101000000.gz", "analysis.json"} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
		old := now.Add(-72 * time.Hour)
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	if err := rotateSiteLogs(now); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"access.log-20260101000000.gz", "error.log-20260101000000.gz"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatal("archive not expired", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "analysis.json")); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(proxyLogRoot, "rotate.conf"))
	if err != nil || !strings.Contains(string(b), "rotate 2\n maxage 2") {
		t.Fatal(err, string(b))
	}
	if err := os.Rename(dir, dir+"-old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dir+"-old", dir); err != nil {
		t.Fatal(err)
	}
	if _, err := site.ProxyLogDirectory(); err == nil {
		t.Fatal("symlink accepted")
	}
}

func TestBrokenProxyLogDirectoryDoesNotBlockOthers(t *testing.T) {
	setupProxyRuntime(t)
	var sites []ProxySite
	for _, domain := range []string{"a.example.com", "b.example.com"} {
		d := testProxyDraft()
		d.Primary = domain
		d.Aliases = nil
		s, err := applyProxyChange(&ProxyChange{Action: "create", Draft: d})
		if err != nil {
			t.Fatal(err)
		}
		sites = append(sites, s)
	}
	dir, _ := sites[0].logDirectory()
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := rotateSiteLogs(time.Now()); err == nil {
		t.Fatal("expected invalid directory error")
	}
	spec, err := os.ReadFile(filepath.Join(proxyLogRoot, "rotate.conf"))
	if err != nil || !bytes.Contains(spec, []byte(sites[1].ID)) || bytes.Contains(spec, []byte(sites[0].ID)) {
		t.Fatal(err, string(spec))
	}
}

func TestProxyRetentionWithoutTraffic(t *testing.T) {
	setupProxyRuntime(t)
	d := testProxyDraft()
	site, err := applyProxyChange(&ProxyChange{Action: "create", Draft: d})
	if err != nil {
		t.Fatal(err)
	}
	dir, _ := site.ProxyLogDirectory()
	for _, base := range []string{"access.log", "error.log"} {
		for _, suffix := range []string{"", "-20261220121212.gz", "-20261220121213.gz", "-20261220121214.gz"} {
			if err := os.WriteFile(filepath.Join(dir, base+suffix), nil, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	d.Config.LogMode = "off"
	d.Config.LogRetentionDays = 1
	if _, err = applyProxyChange(&ProxyChange{Action: "edit", ID: site.ID, Revision: site.Revision, Draft: d}); err != nil {
		t.Fatal(err)
	}
	if err := rotateSiteLogs(time.Now()); err != nil {
		t.Fatal(err)
	}
	for _, base := range []string{"access.log", "error.log"} {
		paths, err := filepath.Glob(filepath.Join(dir, base+"*"))
		if err != nil || len(paths) != 2 || paths[0] != filepath.Join(dir, base) || paths[1] != filepath.Join(dir, base+"-20261220121214.gz") {
			t.Fatal(err, paths)
		}
	}
}

func TestProxyHistoryBoundedPrivateAndRemoved(t *testing.T) {
	setupProxyRuntime(t)
	d := testProxyDraft()
	s, err := applyProxyChange(&ProxyChange{Action: "create", Draft: d})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	dir, _ := s.ProxyLogDirectory()
	var records []legacyLogSummary
	for i := 0; i < 22; i++ {
		var r legacyLogSummary
		r.Saved = now
		r.Report.Start = now.Add(-time.Hour)
		r.Report.End = now
		r.Report.Requests = 22 - i
		r.Answer = "AI RESULT"
		records = append(records, r)
	}
	b, _ := json.Marshal(records)
	if e := os.WriteFile(filepath.Join(dir, "analysis.json"), b, 0600); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		if e := ImportProxyLogHistory(); e != nil {
			t.Fatal(e)
		}
	}
	count := func(id int) int {
		var n int
		if e := database.GetDB().QueryRow("SELECT count(*) FROM log_analysis_jobs WHERE site_id=? AND ai_analysis='AI RESULT'", id).Scan(&n); e != nil {
			t.Fatal(e)
		}
		return n
	}
	if count(s.LogSiteID) != 20 {
		t.Fatal("history limit")
	}
	d.Primary = "other.example.com"
	d.Aliases = nil
	other, err := applyProxyChange(&ProxyChange{Action: "create", Draft: d})
	if err != nil {
		t.Fatal(err)
	}
	if count(other.LogSiteID) != 0 {
		t.Fatal("shared history")
	}
	if _, e := applyProxyChange(&ProxyChange{Action: "delete", ID: s.ID, Revision: s.Revision}); e != nil {
		t.Fatal(e)
	}
	if count(s.LogSiteID) != 0 {
		t.Fatal("saved after deletion")
	}
	if _, e := os.Stat(dir); !os.IsNotExist(e) {
		t.Fatal("recreated logs")
	}
}

func analyzeTestLogs(t *testing.T, s ProxySite, start, end time.Time) (*models.LogAnalysisReport, error) {
	site, err := s.DiagnosticSite()
	if err != nil {
		t.Fatal(err)
	}
	if site.ID == 0 {
		site.ID = -1
	}
	return AnalyzeWebsiteLogs(site, start, end, nil, "zh-CN")
}
