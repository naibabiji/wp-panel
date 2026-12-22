package executor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/naibabiji/wp-panel/database"
	"github.com/naibabiji/wp-panel/models"
)

func TestSSLAutoRenewalEligibility(t *testing.T) {
	for name, tc := range map[string]struct {
		site *models.Website
		want bool
	}{
		"automatic active certificate": {site: &models.Website{Status: models.StatusActive, SSLCertSource: "auto"}, want: true},
		"paused website":               {site: &models.Website{Status: models.StatusPaused, SSLCertSource: "auto"}, want: false},
		"migrated website":             {site: &models.Website{Status: models.StatusMigrated, SSLCertSource: "auto"}, want: false},
		"manual certificate":           {site: &models.Website{Status: models.StatusActive, SSLCertSource: "manual"}, want: false},
		"unknown legacy source":        {site: &models.Website{Status: models.StatusActive}, want: false},
		"missing website":              {site: nil, want: false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := sslAutoRenewalEligible(tc.site); got != tc.want {
				t.Fatalf("eligible=%v, want %v", got, tc.want)
			}
		})
	}
}

func TestRenewSSLPreservesMigratedMaintenanceLink(t *testing.T) {
	previous := database.DB
	dir := t.TempDir()
	if err := database.Open(filepath.Join(dir, "panel.db")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		database.DB.Close()
		database.DB = previous
	})
	if err := database.RunMigrations(); err != nil {
		t.Fatal(err)
	}

	const domain = "migrated.example.com"
	certPath := filepath.Join(dir, "fullchain.pem")
	keyPath := filepath.Join(dir, "privkey.pem")
	expiry, err := writePortableTemporaryCertificate(domain, nil, certPath, keyPath)
	if err != nil {
		t.Fatal(err)
	}
	normalPath := filepath.Join(dir, "site.conf")
	maintenancePath := filepath.Join(dir, ".wp-panel-migration-migration_0000001.conf")
	enabledPath := filepath.Join(dir, "enabled.conf")
	if err := os.WriteFile(maintenancePath, []byte("return 503;"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(maintenancePath, enabledPath); err != nil {
		t.Fatal(err)
	}
	if _, err := database.GetDB().Exec(`INSERT INTO websites
		(name,domain,status,system_user,web_root,log_dir,db_name,db_user,php_pool_path,
		 nginx_conf_path,ssl_enabled,ssl_cert_path,ssl_key_path,ssl_cert_source,ssl_expires_at)
		VALUES (?,?,'migrated','test',?,'','','','',?,1,?,?,'auto',?)`,
		domain, domain, dir, normalPath, certPath, keyPath, expiry); err != nil {
		t.Fatal(err)
	}

	result := executeRenewSSL(&Task{})
	if !result.Success || len(result.Data.(map[string]interface{})["renewed"].([]string)) != 0 {
		t.Fatalf("expected migrated website to be skipped, got %+v", result)
	}
	if target, err := os.Readlink(enabledPath); err != nil || target != maintenancePath {
		t.Fatalf("maintenance link = %q, error = %v", target, err)
	}
}

func TestRenewalLoadsNginxRuntimeSettings(t *testing.T) {
	setupProxyRuntime(t)
	id := insertRegenTestWebsite(t, "renew.example.org", filepath.Join(t.TempDir(), "site.conf"), "active")
	_, err := database.DB.Exec("UPDATE websites SET ssl_enabled=1,access_log_mode='basic',nginx_error_log=1,fastcgi_cache_enabled=1,fastcgi_cache_ttl=610,fastcgi_cache_key='renew',xmlrpc_enabled=1 WHERE id=?", id)
	if err != nil {
		t.Fatal(err)
	}
	w, err := loadNginxWebsite(id)
	if err != nil {
		t.Fatal(err)
	}
	data, err := nginxDataFromSiteChecked(&w)
	if err != nil {
		t.Fatal(err)
	}
	if !data.UseSSL || !data.FCacheEnabled || data.FCacheTTL != 610 || data.FCacheKey != "renew" || !data.XMLRPCEnabled {
		t.Fatal("lost runtime settings")
	}
	for _, typ := range []string{"wordpress", "php"} {
		data.SiteType = typ
		content, err := NewTemplateEngine(t.TempDir()).RenderNginxConfig(data)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"access.log wppanel_basic", "access-security.log wppanel_combined", "error.log error;"} {
			if strings.Count(content, want) != 2 {
				t.Fatal(typ, want)
			}
		}
	}
}
