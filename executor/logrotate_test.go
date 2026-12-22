package executor

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderSiteLogrotateConfigIncludesAllSiteLogs(t *testing.T) {
	config := renderRotation("/www/wwwlogs/example.com", defaultSiteLogRetentionDays, standardLogNames)
	for _, want := range []string{
		"/www/wwwlogs/example.com/access.log",
		"/www/wwwlogs/example.com/error.log",
		"/www/wwwlogs/example.com/wp-security.log",
		"/www/wwwlogs/example.com/wp-sqli-security.log",
		"/www/wwwlogs/example.com/php-error.log",
		"/www/wwwlogs/example.com/php-slow.log",
		"rotate 7",
		"dateext",
		"dateformat -%Y%m%d%H%M%S",
		"maxsize 32M",
		"copytruncate",
	} {
		if !strings.Contains(config, want) {
			t.Fatalf("logrotate config missing %q:\n%s", want, config)
		}
	}
}

func TestCleanSiteLogrotateLogDirRejectsOutsideRoot(t *testing.T) {
	for _, input := range []string{
		"/tmp/example.com",
		"/www/wwwlogs/../secret",
		"www/wwwlogs/example.com",
		"",
	} {
		if _, err := cleanSiteLogrotateLogDir(input); err == nil {
			t.Fatalf("expected %q to be rejected", input)
		}
	}
}

func TestCleanSiteLogrotateLogDirAllowsSiteLogRoot(t *testing.T) {
	got, err := cleanSiteLogrotateLogDir("/www/wwwlogs/example.com/../example.com")
	if err != nil {
		t.Fatalf("expected site log dir to be accepted: %v", err)
	}
	if got != "/www/wwwlogs/example.com" {
		t.Fatalf("clean log dir = %q", got)
	}
}

func TestSitePHPLogRotationPermissions(t *testing.T) {
	bin, err := exec.LookPath("logrotate")
	if err != nil {
		t.Skip("logrotate missing")
	}
	d := t.TempDir()
	cfg := filepath.Join(d, "rotate.conf")
	if err := os.WriteFile(cfg, []byte(renderRotation(d, 14, standardLogNames)), 0600); err != nil {
		t.Fatal(err)
	}
	for name, mode := range map[string]os.FileMode{"php-error.log": 0660, "access.log": 0644} {
		path := filepath.Join(d, name)
		if err := os.WriteFile(path, []byte("entry"), mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command(bin, "-s", filepath.Join(d, "state"), "-f", cfg).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for name, mode := range map[string]os.FileMode{"php-error.log": 0660, "access.log": 0644, "php-error.log-*": 0640, "access.log-*": 0644} {
		paths, err := filepath.Glob(filepath.Join(d, name))
		if err != nil || len(paths) != 1 {
			t.Fatal(name, paths, err)
		}
		st, err := os.Stat(paths[0])
		if err != nil || st.Mode().Perm() != mode {
			t.Fatal(name, st, err)
		}
	}
}
