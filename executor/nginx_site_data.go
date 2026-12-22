package executor

import (
	"path/filepath"
	"strings"

	"github.com/naibabiji/wp-panel/config"
	"github.com/naibabiji/wp-panel/database"
	"github.com/naibabiji/wp-panel/models"
)

func nginxDataFromSiteChecked(site *models.Website) (*NginxSiteData, error) {
	cfg := config.AppConfig
	aliases := splitAliases(site.Aliases)
	accessLogMode := site.AccessLogMode
	if accessLogMode == "" {
		accessLogMode = "off"
	}
	templateVer := site.TemplateVersion
	if templateVer == "" {
		templateVer = "v1.0"
	}
	fCacheTTL := site.FCacheTTL
	if fCacheTTL <= 0 {
		fCacheTTL = 300
	}

	data := &NginxSiteData{
		Domain:        site.Domain,
		Aliases:       aliases,
		ServerNames:   buildServerNames(site.Domain, aliases),
		WebRoot:       EffectiveDocumentRoot(site.WebRoot, site.SiteType, site.DocumentRootSubdir),
		LogDir:        site.LogDir,
		SystemUser:    site.SystemUser,
		UseSSL:        site.SSLEnabled,
		SiteType:      site.SiteType,
		SSLCertPath:   site.SSLCertPath,
		SSLKeyPath:    site.SSLKeyPath,
		PHPProxy:      "unix:" + phpSocketPath(cfg, site.PHPPoolPath, site.Domain),
		TemplateVer:   templateVer,
		AccessLogMode: accessLogMode, NginxErrorLog: site.NginxErrorLog,
		FCacheEnabled: site.FCacheEnabled,
		FCacheTTL:     fCacheTTL,
		FCacheKey:     site.FCacheKey,
		XMLRPCEnabled: site.XMLRPCEnabled,
	}
	if runtime, err := ResolveCDNRealIPRuntime(site); err != nil {
		return nil, err
	} else if runtime.Enabled {
		data.CDNRealIPEnabled = true
		data.CDNRealIPHeader = runtime.HeaderName
		data.CDNRealIPRanges = runtime.IPRanges
		data.CDNRealIPCompat = runtime.Compatible
	}
	if data.UseSSL {
		if data.SSLCertPath == "" {
			data.SSLCertPath = filepath.Join(cfg.Paths.Certificates, site.Domain, "fullchain.pem")
		}
		if data.SSLKeyPath == "" {
			data.SSLKeyPath = filepath.Join(cfg.Paths.Certificates, site.Domain, "privkey.pem")
		}
	}
	return data, nil
}

func splitAliases(raw string) []string {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, "\n")
	aliases := make([]string, 0, len(parts))
	for _, alias := range parts {
		alias = strings.TrimSpace(alias)
		if alias != "" {
			aliases = append(aliases, alias)
		}
	}
	return aliases
}

// Keep background publications (including certificate renewal) on the same
// persisted configuration as administrator-triggered Nginx rebuilds.
func loadNginxWebsite(id int) (models.Website, error) {
	w := models.Website{ID: id}
	err := database.GetDB().QueryRow(`SELECT domain,aliases,status,system_user,web_root,document_root_subdir,log_dir,
 php_pool_path,nginx_conf_path,site_type,ssl_enabled,ssl_cert_path,ssl_key_path,ssl_cert_source,template_version,ssl_expires_at,
 access_log_mode,nginx_error_log,fastcgi_cache_enabled,fastcgi_cache_ttl,fastcgi_cache_key,xmlrpc_enabled,cdn_realip_enabled
 FROM websites WHERE id=?`, id).Scan(&w.Domain, &w.Aliases, &w.Status, &w.SystemUser, &w.WebRoot, &w.DocumentRootSubdir, &w.LogDir,
		&w.PHPPoolPath, &w.NginxConfPath, &w.SiteType, &w.SSLEnabled, &w.SSLCertPath, &w.SSLKeyPath, &w.SSLCertSource, &w.TemplateVersion, &w.SSLExpiresAt,
		&w.AccessLogMode, &w.NginxErrorLog, &w.FCacheEnabled, &w.FCacheTTL, &w.FCacheKey, &w.XMLRPCEnabled, &w.CDNRealIPEnabled)
	if err == nil && w.CDNRealIPEnabled {
		w.CDNRealIPGroups, err = GetWebsiteCDNRealIPGroups(id)
	}
	return w, err
}
