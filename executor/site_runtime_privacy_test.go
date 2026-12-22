package executor

import (
	"github.com/naibabiji/wp-panel/config"
	"github.com/naibabiji/wp-panel/database"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSiteRuntimeSnapshot(t *testing.T) {
	setupSiteProvisioningConflictTest(t)
	old, oldDir := config.AppConfig, nginxCustomDir
	t.Cleanup(func() { config.AppConfig, nginxCustomDir = old, oldDir })
	config.AppConfig = &config.Config{}
	dir := t.TempDir()
	config.AppConfig.Paths.NginxSitesAvailable = dir
	config.AppConfig.Paths.PHPFPMPool = dir
	nginxCustomDir = dir
	s := AIDevelopmentSite{Domain: "one.example", NginxConfPath: filepath.Join(dir, "server.conf"), PHPPoolPath: filepath.Join(dir, "php.conf")}
	for name, data := range map[string]string{"server.conf": "site rules", "one.example.conf": "custom rules", "one.example.pre.conf": "pre rules", "two.example.conf": "SECRET", "php.conf": "env[KEY] = SECRET\nphp_admin_value[memory_limit] = 128M"} {
		if e := os.WriteFile(filepath.Join(dir, name), []byte(data), 0644); e != nil {
			t.Fatal(e)
		}
	}
	b, e := siteRuntimeSnapshot(s)
	if e != nil || strings.Contains(string(b), "SECRET") {
		t.Fatal(e, string(b))
	}
	for _, v := range []string{"site rules", "custom rules", "pre rules", "128M"} {
		if !strings.Contains(string(b), v) {
			t.Fatal(v)
		}
	}
	mustExec(t, database.GetDB(), `INSERT INTO websites(name,domain,system_user,web_root,log_dir,db_name,db_user,php_pool_path,nginx_conf_path) VALUES('orig','one.example','wp_one','/one','/logs','db1','user1','pool1','one'),('collide','one.example.pre','wp_two','/two','/logs2','db2','user2','pool2','two')`)
	for _, domain := range []string{"one.example", "one.example.pre"} {
		site := s
		site.Domain = domain
		data, err := siteRuntimeSnapshot(site)
		if err != nil || strings.Contains(string(data), "pre rules") || !strings.Contains(string(data), "ambiguous") {
			t.Fatalf("overlapping snippets for %s: %v", domain, err)
		}
	}
	if e = privateConfigFile(s.NginxConfPath); e != nil {
		t.Fatal(e)
	}
	st, e := os.Stat(s.NginxConfPath)
	if e != nil || st.Mode().Perm() != 0600 {
		t.Fatal("wrong mode")
	}
	s.NginxConfPath = filepath.Join(dir, "link")
	if e = os.Symlink(filepath.Join(dir, "two.example.conf"), s.NginxConfPath); e != nil {
		t.Fatal(e)
	}
	if _, e = siteRuntimeSnapshot(s); e == nil {
		t.Fatal("accepted symlink")
	}
	if summary := nginxRuntimeSummary([]byte("worker_processes auto;\nserver_name SECRET;\nworker_connections 1024;\ninclude SECRET;")); strings.Contains(summary, "SECRET") || !strings.Contains(summary, "1024") {
		t.Fatal(summary)
	}
}
