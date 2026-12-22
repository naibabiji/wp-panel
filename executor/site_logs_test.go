package executor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/naibabiji/wp-panel/database"
	"github.com/naibabiji/wp-panel/models"
)

func TestSharedLogModesAndTiming(t *testing.T) {
	for _, typ := range []string{"wordpress", "php"} {
		for mode, marker := range map[string]string{"basic": "wppanel_basic if=$wp_hc_loggable", "error_only": "wppanel_combined if=$wp_loggable", "full": "wppanel_combined if=$wp_hc_loggable", "off": "error_log /www/wwwlogs/example.org/error.log error;"} {
			s, e := NewTemplateEngine(t.TempDir()).RenderNginxConfig(&NginxSiteData{Domain: "example.org", SiteType: typ, AccessLogMode: mode, NginxErrorLog: 1})
			if e != nil || !strings.Contains(s, marker) || !strings.Contains(s, "error_log /www/wwwlogs/example.org/error.log error;") || strings.Contains(s, "access-security.log") != (mode == "basic") {
				t.Fatal(typ, mode, e)
			}
		}
	}
	site := &models.Website{ID: 1, LogDir: t.TempDir(), Domain: "test.example"}
	content := `192.0.2.1 - - [20/Dec/2026:01:47:40 +0000] "GET /a?custom=PRIVATE HTTP/1.1" 502 17 "-" "Browser" rt=2.4 uct="0.03, 0.05" urt="0.4, 2" us="500, 502" cache=MISS peer=192.0.2.1
192.0.2.2 - - [20/Dec/2026:01:47:40 +0000] "-" 400 9 "-" "-"
{"time":"2026-12-20T01:47:39+00:00","method":"GET","status":502,"bytes":4,"duration":0.21,"connect":"-","response":"-","upstream":"-"}
`
	if err := os.WriteFile(filepath.Join(site.LogDir, "access.log-20261220030000"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	end := start.Add(2 * time.Hour)
	r, e := AnalyzeWebsiteLogs(site, start, end, nil, "zh-CN")
	if e != nil || r.AccessRequests != 3 || r.UniqueIPs != 2 || r.Timing.WithIP != 2 || r.Timing.Timed != 2 || r.Timing.Bytes != 30 || r.Timing.Missed != 0 || len(r.Timing.Slow) != 1 || r.Timing.Slow[0].Name != "/a" || r.Timing.Cache[0].Name != "MISS" || r.Timing.Upstream[0].Name != "502" || len(r.TopPaths) != 1 {
		t.Fatal(r, e)
	}
	d, e := AnalyzeWebsiteLogDetails(site, start, end, nil, "status", "502", 1, 10)
	if e != nil || d.Total != 2 || d.UniqueIPs != 1 || d.UniquePaths != 1 {
		t.Fatal(e, d)
	}
	_, prompt, e := BuildLogAnalysisPrompt(r)
	if e != nil || strings.Contains(prompt, "PRIVATE") {
		t.Fatal("query sent to AI", e)
	}
}

func TestProxyLogSessionNoRawEvidenceOrWordPressTools(t *testing.T) {
	setupProxyRuntime(t)
	p, e := applyProxyChange(&ProxyChange{Action: "create", Draft: testProxyDraft()})
	if e != nil {
		t.Fatal(e)
	}
	s, e := p.DiagnosticSite()
	if e != nil || s.ID >= 0 {
		t.Fatal(e)
	}
	start := time.Now().Add(-time.Hour)
	end := time.Now()
	b, _ := json.Marshal(accessRecord{Time: start.Add(time.Minute), IP: "192.0.2.22", Path: "/PRIVATE?custom=PRIVATE", UA: "PRIVATE", Status: 502, Bytes: 40, Duration: 2, Response: "1.8", Route: "PRIVATE"})
	if e = os.WriteFile(filepath.Join(s.LogDir, "access.log"), b, 0600); e != nil {
		t.Fatal(e)
	}
	r, e := AnalyzeWebsiteLogs(s, start, end, nil, "zh-CN")
	if e != nil {
		t.Fatal(e)
	}
	job := &models.LogAnalysisJob{ID: 1, Domain: s.Domain, SiteID: s.ID, StartAt: start, EndAt: end, LocalReport: r}
	res, e := database.DB.Exec("INSERT INTO ai_sessions(site_id,symptom) VALUES(?,'log_analysis')", s.ID)
	if e != nil {
		t.Fatal(e)
	}
	id, _ := res.LastInsertId()
	_, prompt, _, e := BuildAILogDiagnosticPrompt(s, job, int(id), "status", "502")
	if e != nil || !json.Valid([]byte(prompt)) || !strings.Contains(prompt, "IP-01") || !strings.Contains(prompt, "Latency") || strings.Contains(prompt, "PRIVATE") || strings.Contains(prompt, "192.0.2.22") || strings.Contains(prompt, "wp_config") {
		t.Fatal("invalid log diagnosis", e, prompt)
	}

	for _, scenario := range []string{"present", "expired", "unreadable"} {
		if scenario == "expired" {
			if err := os.Truncate(filepath.Join(s.LogDir, "access.log"), 0); err != nil {
				t.Fatal(err)
			}
		}
		if scenario == "unreadable" {
			s.LogDir = t.TempDir()
		}
		_, text, events, err := BuildAILogDiagnosticPrompt(s, job, int(id), "path", "/PRIVATE")
		data, _ := json.Marshal(events)
		if err != nil || strings.Contains(text+string(data), "PRIVATE") || !strings.Contains(text, "[path]") {
			t.Fatal("path disclosure", scenario, err)
		}
	}
}

func TestLegacyReportRetainsClassificationWithoutTiming(t *testing.T) {
	var r models.LogAnalysisReport
	if e := json.Unmarshal([]byte(`{"access_requests":10,"classification_version":1,"traffic_categories":[{"key":"page_like","count":10}]}`), &r); e != nil {
		t.Fatal(e)
	}
	for _, v := range []*models.LogAnalysisReport{&r, sanitizeLogReportForAISession(&r)} {
		raw, err := json.Marshal(v)
		if err != nil || strings.Contains(string(raw), `"timing"`) || !strings.Contains(string(raw), "page_like") {
			t.Fatal(string(raw), err)
		}
	}
}
