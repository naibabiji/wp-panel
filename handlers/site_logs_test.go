package handlers

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestProxyLogFileOperations(t *testing.T) {
	dir := t.TempDir()
	r := gin.New()
	target := siteLogTarget{proxy: true, kind: "access", dir: dir}
	r.GET("/logs", target.preview)
	r.GET("/files", target.files)
	r.GET("/download", target.download)
	r.DELETE("/logs", target.clear)
	req := func(method, path string, status int) string {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(method, path, nil))
		if w.Code != status {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
		return w.Body.String()
	}
	archive := "access.log-20261220123254.gz"
	for name, data := range map[string]string{"access.log": "older\nsecond\nthird\n", archive: "archive", "error.log": "private", "analysis.json": "history", "access.log.1": "ignored"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if b := req("GET", "/logs?lines=2", 200); strings.Contains(b, "older") || !strings.Contains(b, "second") || !strings.Contains(b, "third") {
		t.Fatal(b)
	}
	if b := req("GET", "/files", 200); !strings.Contains(b, archive) || strings.Contains(b, "error.log") || strings.Contains(b, "analysis.json") || strings.Contains(b, "access.log.1") {
		t.Fatal(b)
	}
	for _, name := range []string{"error.log", "analysis.json", "../access.log", "access.log.1", "access.log-20261220123254.gz.bak"} {
		req("GET", "/download?file="+name, 400)
	}
	req("DELETE", "/logs?file="+archive, 400)
	req("DELETE", "/logs", 200)
	if req("GET", "/download?file=access.log", 200) != "" || req("GET", "/download?file="+archive, 200) != "archive" {
		t.Fatal("wrong file cleared")
	}
	if err := os.Remove(filepath.Join(dir, "access.log")); err != nil {
		t.Fatal(err)
	}
	for _, link := range []func(string, string) error{os.Symlink, os.Link} {
		p := filepath.Join(dir, "access.log")
		if err := link(filepath.Join(dir, "error.log"), p); err != nil {
			t.Fatal(err)
		}
		req("GET", "/logs", 403)
		req("GET", "/download?file=access.log", 403)
		req("DELETE", "/logs", 403)
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
	}
}

func TestProxyLogSecurityTypeRejected(t *testing.T) {
	r := gin.New()
	r.GET("/proxy/:id/logs", ProxyViewLogs)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/proxy/example/logs?type=security", nil))
	if w.Code != 400 {
		t.Fatal(w.Code)
	}
}

func TestTailLogBoundaries(t *testing.T) {
	for _, tc := range []struct {
		data string
		n    int
		want string
	}{
		{"", 200, ""}, {"one\ntwo", 1, "two"}, {"one\ntwo\n", 2, "one\ntwo"},
		{strings.Repeat("1234567890\n", 8000), 5000, strings.TrimSuffix(strings.Repeat("1234567890\n", 5000), "\n")},
	} {
		p := filepath.Join(t.TempDir(), "tail.log")
		if err := os.WriteFile(p, []byte(tc.data), 0600); err != nil {
			t.Fatal(err)
		}
		if got := tailFile(p, tc.n); got != tc.want {
			t.Fatalf("got %d bytes for %d lines", len(got), tc.n)
		}
	}
}
