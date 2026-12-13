package executor

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/naibabiji/wp-panel/database"
)

func TestWaitForPHPFPMSocket(t *testing.T) {
	path := filepath.Join(t.TempDir(), "php-fpm.sock")
	if err := waitForPHPFPMSocket(path, 1, 0); err == nil {
		t.Fatal("missing socket should time out")
	}
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := waitForPHPFPMSocket(path, 1, 0); err == nil {
		t.Fatal("regular file should not satisfy socket readiness")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if err := waitForPHPFPMSocket(path, 1, time.Millisecond); err != nil {
		t.Fatalf("existing socket should be accepted: %v", err)
	}
}

func setupPHPFPMPoolRestoreTest(t *testing.T) {
	t.Helper()
	oldWrite := writePHPFPMPoolFile
	oldRemove := removePHPFPMPoolFile
	oldServiceAction := runPHPFPMServiceAction
	t.Cleanup(func() {
		writePHPFPMPoolFile = oldWrite
		removePHPFPMPoolFile = oldRemove
		runPHPFPMServiceAction = oldServiceAction
	})
}

func TestRestorePHPFPMPoolRestoresFileServiceAndSocket(t *testing.T) {
	setupPHPFPMPoolRestoreTest(t)
	dir := t.TempDir()
	target := filepath.Join(dir, "site.conf")
	socket := filepath.Join(dir, "site.sock")
	if err := os.WriteFile(target, []byte("new"), 0644); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	actions := 0
	runPHPFPMServiceAction = func(action string) error {
		actions++
		if action != "restart" {
			t.Fatalf("action=%q, want restart", action)
		}
		return nil
	}
	if err := restorePHPFPMPool(target, []byte("old"), true, true, socket); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "old" || actions != 1 {
		t.Fatalf("content=%q actions=%d", content, actions)
	}
}

func TestRestoreNewPHPFPMPoolDoesNotWaitForRemovedSocket(t *testing.T) {
	setupPHPFPMPoolRestoreTest(t)
	target := filepath.Join(t.TempDir(), "site.conf")
	if err := os.WriteFile(target, []byte("new"), 0644); err != nil {
		t.Fatal(err)
	}
	runPHPFPMServiceAction = func(action string) error {
		if action != "restart" {
			t.Fatalf("action = %q, want restart", action)
		}
		return nil
	}
	if err := restorePHPFPMPool(target, nil, false, true, filepath.Join(filepath.Dir(target), "absent.sock")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("new pool config must be removed: %v", err)
	}
}

func TestRestorePHPFPMPoolReportsFileRestoreFailure(t *testing.T) {
	setupPHPFPMPoolRestoreTest(t)
	writePHPFPMPoolFile = func(string, []byte, os.FileMode) error { return fmt.Errorf("disk full") }
	if err := restorePHPFPMPool("site.conf", []byte("old"), true, false, "site.sock"); err == nil || !strings.Contains(err.Error(), "恢复旧 Pool 文件失败") {
		t.Fatalf("error=%v, want file restore failure", err)
	}
}

func TestRestorePHPFPMPoolReportsRestartFailure(t *testing.T) {
	setupPHPFPMPoolRestoreTest(t)
	target := filepath.Join(t.TempDir(), "site.conf")
	runPHPFPMServiceAction = func(string) error { return fmt.Errorf("restart failed") }
	if err := restorePHPFPMPool(target, []byte("old"), true, true, "site.sock"); err == nil || !strings.Contains(err.Error(), "重启 PHP-FPM 失败") {
		t.Fatalf("error=%v, want restart failure", err)
	}
}

func TestWriteNginxConfigAfterBackupRestoresOldConfigOnWriteFailure(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "example.conf")
	backup := filepath.Join(dir, "example.conf.bak")
	if err := os.WriteFile(backup, []byte("old config"), 0644); err != nil {
		t.Fatal(err)
	}
	writeErr := fmt.Errorf("disk full")
	err := writeNginxConfigAfterBackup(target, backup, []byte("new config"), func(string, []byte, os.FileMode) error {
		return writeErr
	})
	if err == nil || !strings.Contains(err.Error(), "旧配置已恢复") {
		t.Fatalf("error=%v, want restored failure", err)
	}
	content, readErr := os.ReadFile(target)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(content) != "old config" {
		t.Fatalf("target=%q, want old config", content)
	}
	if _, statErr := os.Stat(backup); !os.IsNotExist(statErr) {
		t.Fatalf("backup should have moved back, stat error=%v", statErr)
	}
}

func TestWriteNginxConfigAfterBackupReportsRestoreFailure(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "missing", "example.conf")
	backup := filepath.Join(dir, "example.conf.bak")
	if err := os.WriteFile(backup, []byte("old config"), 0644); err != nil {
		t.Fatal(err)
	}
	err := writeNginxConfigAfterBackup(target, backup, []byte("new config"), func(string, []byte, os.FileMode) error {
		return fmt.Errorf("disk full")
	})
	if err == nil || !strings.Contains(err.Error(), "恢复旧配置也失败") {
		t.Fatalf("error=%v, want restore failure", err)
	}
}

func TestNginxGlobalLogMapConfigPreservesConnectionPeer(t *testing.T) {
	config := nginxGlobalLogMapConfig()
	for _, want := range []string{"log_format wppanel_combined", "$remote_addr", "peer=$realip_remote_addr';"} {
		if !strings.Contains(config, want) {
			t.Fatalf("nginxGlobalLogMapConfig() missing %q", want)
		}
	}
}

func TestNginxGlobalLogMapConfigDefinesConservativeScanProtection(t *testing.T) {
	config := nginxGlobalLogMapConfig()
	for _, want := range []string{
		"map $uri $wp_sensitive_path_blocked {",
		"map $uri $wp_scan_probe_hit {",
		`~*^/api/(?:env|config|settings)/?$ 1;`,
		`~*(?:^|/)(?:secrets\.(?:json|ya?ml)|settings\.py|application\.properties|config\.toml)/?$ 1;`,
		`1 "$server_name:$binary_remote_addr";`,
		"limit_req_zone $wp_scan_probe_key zone=wp_scan_limit:10m rate=30r/m;",
		"map $request_uri $wp_sqli_block_hit {",
		`map "$wp_uri_security_loggable$wp_sqli_probe_hit$wp_sqli_block_hit$wp_fake_search_bot_hit$wp_scan_probe_hit" $wp_security_loggable {`,
	} {
		if !strings.Contains(config, want) {
			t.Fatalf("nginxGlobalLogMapConfig() missing %q", want)
		}
	}

	scanMapStart := strings.Index(config, "map $uri $wp_scan_probe_hit {")
	if scanMapStart < 0 {
		t.Fatal("could not find wp_scan_probe_hit map")
	}
	scanMapEnd := strings.Index(config[scanMapStart:], "\n}\n\nmap $wp_scan_probe_hit")
	if scanMapEnd < 0 {
		t.Fatal("could not isolate wp_scan_probe_hit map")
	}
	scanMap := config[scanMapStart : scanMapStart+scanMapEnd]
	for _, forbidden := range []string{
		`~*\.json`,
		`~*\.ya?ml`,
		`~*\.zip`,
		`~*^/(?:api|config|settings|backup)/`,
	} {
		if strings.Contains(scanMap, forbidden) {
			t.Fatalf("scan protection must not contain broad or spoofable rule %q", forbidden)
		}
	}
	if strings.Contains(config[scanMapStart:], "wordpress_logged_in") {
		t.Fatal("scan limiter must not use a spoofable WordPress cookie exemption")
	}
}

func TestScanRateLimitAppliesOnlyToWordPressTemplates(t *testing.T) {
	const scanLimit = "limit_req zone=wp_scan_limit burst=20 nodelay;"
	for name, tmpl := range map[string]string{
		"wordpress-http":  nginxHTTPTemplate,
		"wordpress-https": nginxHTTPSTemplate,
	} {
		if !strings.Contains(tmpl, scanLimit) {
			t.Fatalf("%s template missing WordPress scan limit", name)
		}
	}
	for name, tmpl := range map[string]string{
		"php-http":  phpHTTPTemplate,
		"php-https": phpHTTPSTemplate,
	} {
		if strings.Contains(tmpl, scanLimit) {
			t.Fatalf("%s template must not apply WordPress scan limit", name)
		}
	}
}

func TestSensitiveRootFileBlockAppliesToAllSiteTypes(t *testing.T) {
	const rule = "if ($wp_sensitive_path_blocked) { return 404; }"
	for name, tmpl := range map[string]string{
		"wordpress-http":  nginxHTTPTemplate,
		"wordpress-https": nginxHTTPSTemplate,
		"php-http":        phpHTTPTemplate,
		"php-https":       phpHTTPSTemplate,
	} {
		if !strings.Contains(tmpl, rule) {
			t.Fatalf("%s template missing conservative sensitive-file block", name)
		}
	}
}

func TestNginxSecurityMapRegexBehavior(t *testing.T) {
	config := nginxGlobalLogMapConfig()

	assertNginxMapMatches(t, config, "$wp_sensitive_path_blocked", []string{
		"/.env", "/.ENV.production", "/.git/HEAD", "/secrets.JSON", "/config.toml/",
	}, []string{
		"/.gitignore", "/assets/secrets.json", "/api/config", "/data.json", "/archive.zip",
	})
	assertNginxMapMatches(t, config, "$wp_scan_probe_hit", []string{
		"/api/settings/", "/phpinfo.php", "/backend/settings.py", "/PHPTEST.php",
	}, []string{
		"/wp-json/wp/v2/posts", "/wp-admin/", "/webhook/settings", "/data.json", "/api/configuration",
	})
}

func assertNginxMapMatches(t *testing.T, config, variable string, matches, rejects []string) {
	t.Helper()
	startMarker := "map $uri " + variable + " {"
	start := strings.Index(config, startMarker)
	if start < 0 {
		t.Fatalf("missing map %s", variable)
	}
	end := strings.Index(config[start:], "\n}")
	if end < 0 {
		t.Fatalf("unterminated map %s", variable)
	}

	var expressions []*regexp.Regexp
	for _, line := range strings.Split(config[start:start+end], "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 2 || !strings.HasPrefix(fields[0], "~*") {
			continue
		}
		// These generated maps use PCRE non-capturing groups, while Go's regexp
		// parser does not. Capturing groups have identical matching behavior here.
		pattern := strings.ReplaceAll(strings.TrimPrefix(fields[0], "~*"), "(?:", "(")
		expressions = append(expressions, regexp.MustCompile("(?i)"+pattern))
	}
	if len(expressions) == 0 {
		t.Fatalf("map %s contains no regex rules", variable)
	}

	matchesAny := func(uri string) bool {
		for _, expression := range expressions {
			if expression.MatchString(uri) {
				return true
			}
		}
		return false
	}
	for _, uri := range matches {
		if !matchesAny(uri) {
			t.Errorf("map %s should match %q", variable, uri)
		}
	}
	for _, uri := range rejects {
		if matchesAny(uri) {
			t.Errorf("map %s should reject %q", variable, uri)
		}
	}
}

func TestCleanupNginxConfigBackupsKeepsNewestForTargetOnly(t *testing.T) {
	dir := t.TempDir()
	files := []string{
		"example.com.conf.bak.100",
		"example.com.conf.bak.200",
		"example.com.conf.bak.300",
		"example.com.conf.bak.bad",
		"other.com.conf.bak.100",
		"notes.txt",
	}
	for _, name := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
	}

	removed := cleanupNginxConfigBackups(dir, "/etc/nginx/sites-available/example.com.conf", 2)
	if removed != 1 {
		t.Fatalf("removed = %d, want 1", removed)
	}

	if _, err := os.Stat(filepath.Join(dir, "example.com.conf.bak.100")); !os.IsNotExist(err) {
		t.Fatalf("oldest target backup still exists or stat failed: %v", err)
	}
	for _, name := range []string{
		"example.com.conf.bak.200",
		"example.com.conf.bak.300",
		"example.com.conf.bak.bad",
		"other.com.conf.bak.100",
		"notes.txt",
	} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("%s should remain: %v", name, err)
		}
	}
}

func TestCleanupNginxConfigBackupsDefaultsKeepCount(t *testing.T) {
	dir := t.TempDir()
	for i := int64(1); i <= nginxConfigBackupKeepCount+1; i++ {
		name := fmt.Sprintf("example.com.conf.bak.%d", i)
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
	}

	removed := cleanupNginxConfigBackups(dir, "/etc/nginx/sites-available/example.com.conf", 0)
	if removed != 1 {
		t.Fatalf("removed = %d, want 1", removed)
	}
}

func TestCleanupNginxConfigBackupsNoopCases(t *testing.T) {
	if removed := cleanupNginxConfigBackups(filepath.Join(t.TempDir(), "missing"), "/etc/nginx/sites-available/example.com.conf", 2); removed != 0 {
		t.Fatalf("missing dir removed = %d, want 0", removed)
	}

	dir := t.TempDir()
	for _, name := range []string{"other.conf.bak.1", "example.com.conf.tmp", "example.com.conf.bak.bad"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if removed := cleanupNginxConfigBackups(dir, "/etc/nginx/sites-available/example.com.conf", 2); removed != 0 {
		t.Fatalf("unmatched files removed = %d, want 0", removed)
	}

	for _, name := range []string{"example.com.conf.bak.1", "example.com.conf.bak.2"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if removed := cleanupNginxConfigBackups(dir, "/etc/nginx/sites-available/example.com.conf", 2); removed != 0 {
		t.Fatalf("exact keep count removed = %d, want 0", removed)
	}
}

func TestWordPressTemplatesBlockRuntimePHPExecution(t *testing.T) {
	rule := "wp-content/(?!plugins/|themes/|mu-plugins/).*\\.(php|phtml|phar|php[0-9])"
	rootConfigRule := "wp-config\\.php|wordfence-waf\\.php|php\\.ini"
	for name, tmpl := range map[string]string{
		"http":  nginxHTTPTemplate,
		"https": nginxHTTPSTemplate,
	} {
		if !strings.Contains(tmpl, rule) {
			t.Fatalf("%s template missing wp-content runtime PHP deny rule", name)
		}
		if !strings.Contains(tmpl, rootConfigRule) {
			t.Fatalf("%s template missing root config deny rule", name)
		}
		phpLocationIndex := strings.Index(tmpl, "location ~ \\.php$")
		if phpLocationIndex < 0 {
			t.Fatalf("%s template missing generic PHP location", name)
		}
		if strings.Index(tmpl, rule) > phpLocationIndex {
			t.Fatalf("%s template deny rule must appear before generic PHP location", name)
		}
		if strings.Index(tmpl, rootConfigRule) > phpLocationIndex {
			t.Fatalf("%s template root config deny rule must appear before generic PHP location", name)
		}
	}
	for name, tmpl := range map[string]string{
		"php-http":  phpHTTPTemplate,
		"php-https": phpHTTPSTemplate,
	} {
		if strings.Contains(tmpl, rule) {
			t.Fatalf("%s template should not include WordPress runtime PHP rule", name)
		}
	}
}

func TestFastCGICacheTemplatesDoNotCacheRedirects(t *testing.T) {
	for name, tmpl := range map[string]string{
		"wordpress-http":  nginxHTTPTemplate,
		"wordpress-https": nginxHTTPSTemplate,
		"php-http":        phpHTTPTemplate,
		"php-https":       phpHTTPSTemplate,
	} {
		if !strings.Contains(tmpl, "fastcgi_cache_valid 200 {{.FCacheTTL}}s;") {
			t.Fatalf("%s template must cache successful responses", name)
		}
		if strings.Contains(tmpl, "fastcgi_cache_valid 200 301") {
			t.Fatalf("%s template must not cache redirects", name)
		}
	}
}

func TestFastCGICacheTemplatesUseShortTTLFor404(t *testing.T) {
	for name, tmpl := range map[string]string{
		"wordpress-http":  nginxHTTPTemplate,
		"wordpress-https": nginxHTTPSTemplate,
		"php-http":        phpHTTPTemplate,
		"php-https":       phpHTTPSTemplate,
	} {
		if !strings.Contains(tmpl, "fastcgi_cache_valid 404 1m;") {
			t.Fatalf("%s template must cache 404 responses with a short, independent TTL", name)
		}
		// 绝不能忽略 Set-Cookie：匿名访客响应里可能带 Set-Cookie（比如 WooCommerce
		// 购物车令牌），忽略这个头会导致该响应被缓存后回放给所有后续访客，跨用户泄露。
		// 检查的是具体的指令行本身，不是整个模板文本——模板里的解释性注释会提到
		// "Set-Cookie" 这个词，不能用简单的整体 Contains 判断，否则会把注释也误判进去。
		for _, line := range strings.Split(tmpl, "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "fastcgi_ignore_headers") && strings.Contains(trimmed, "Set-Cookie") {
				t.Fatalf("%s template must never ignore Set-Cookie in fastcgi_ignore_headers (cross-user cookie leak risk): %q", name, trimmed)
			}
		}
		if !strings.Contains(tmpl, "add_header X-FastCGI-Cache $upstream_cache_status always;") {
			t.Fatalf("%s template must use 'always' so the cache-status header shows up on error responses too (nginx omits add_header on non-2xx/3xx by default)", name)
		}
	}

	// 真机验证过：WordPress 在 404 页面自带 Cache-Control: no-store 之类的响应头，
	// 不加 fastcgi_ignore_headers 的话上面那条 404 缓存规则完全不会生效。这个例外
	// 只对 WordPress 站点成立（nocache_headers() 是 WP 核心的确切行为）；通用 PHP
	// 站点的 location 块没有 cookie/URI 白名单保护，个性化页面如果只靠 Cache-Control
	// 防止被缓存，忽略这个头会导致跨用户缓存串号，所以通用 PHP 模板绝不能加这条指令。
	for name, tmpl := range map[string]string{
		"wordpress-http":  nginxHTTPTemplate,
		"wordpress-https": nginxHTTPSTemplate,
	} {
		if !strings.Contains(tmpl, "fastcgi_ignore_headers Cache-Control Expires;") {
			t.Fatalf("%s template must ignore upstream Cache-Control/Expires so 404 caching actually takes effect", name)
		}
	}
	for name, tmpl := range map[string]string{
		"php-http":  phpHTTPTemplate,
		"php-https": phpHTTPSTemplate,
	} {
		if strings.Contains(tmpl, "fastcgi_ignore_headers") {
			t.Fatalf("%s template must not ignore Cache-Control/Expires: generic PHP sites lack WordPress's cookie/URI bypass whitelist, so a personalized page relying only on Cache-Control: no-store could be cached and leaked across users", name)
		}
	}
}

func TestFastCGICacheTemplatesEnableBackgroundUpdate(t *testing.T) {
	for name, tmpl := range map[string]string{
		"wordpress-http":  nginxHTTPTemplate,
		"wordpress-https": nginxHTTPSTemplate,
		"php-http":        phpHTTPTemplate,
		"php-https":       phpHTTPSTemplate,
	} {
		if !strings.Contains(tmpl, "fastcgi_cache_background_update on;") {
			t.Fatalf("%s template must serve stale content while refreshing in the background", name)
		}
	}
}

func TestFastCGICacheTemplatesUseTrackingParamAwareBypass(t *testing.T) {
	for name, tmpl := range map[string]string{
		"wordpress-http":  nginxHTTPTemplate,
		"wordpress-https": nginxHTTPSTemplate,
		"php-http":        phpHTTPTemplate,
		"php-https":       phpHTTPSTemplate,
	} {
		if !strings.Contains(tmpl, `if ($wp_cache_skip_args != "") { set $wp_skip_cache 1; }`) {
			t.Fatalf("%s template must bypass cache based on $wp_cache_skip_args (marketing-tracking-aware), not raw $query_string", name)
		}
		if strings.Contains(tmpl, `if ($query_string != "")`) {
			t.Fatalf("%s template should no longer bypass cache on any non-empty query string", name)
		}
	}
}

func TestWordPressFastCGICacheTemplatesBypassRESTAPI(t *testing.T) {
	for name, tmpl := range map[string]string{
		"wordpress-http":  nginxHTTPTemplate,
		"wordpress-https": nginxHTTPSTemplate,
	} {
		if !strings.Contains(tmpl, "/wp-json/") {
			t.Fatalf("%s template must bypass cache for /wp-json/ (REST API) requests", name)
		}
	}
}

func TestSSLTemplatesServeHTTPACMEChallengeWithoutRedirect(t *testing.T) {
	for name, tmpl := range map[string]string{
		"wordpress": nginxHTTPSTemplate,
		"php":       phpHTTPSTemplate,
	} {
		firstServerEnd := strings.Index(tmpl, "\n}\n\nserver {")
		if firstServerEnd < 0 {
			t.Fatalf("%s SSL template missing separate HTTP and HTTPS servers", name)
		}
		httpServer := tmpl[:firstServerEnd]

		for _, want := range []string{
			"root {{.WebRoot}};",
			`add_header Cache-Control "no-store, no-cache, max-age=0, must-revalidate" always;`,
			"location ^~ /.well-known/acme-challenge/ {\n        try_files $uri =404;\n    }",
			"location / {\n        return 301 https://$host$request_uri;\n    }",
		} {
			if !strings.Contains(httpServer, want) {
				t.Fatalf("%s SSL template HTTP server missing %q", name, want)
			}
		}
		if strings.Contains(httpServer, "\n    return 301 https://$host$request_uri;\n") {
			t.Fatalf("%s SSL template must not redirect every HTTP request at server scope", name)
		}
	}
}

func TestWPSecurityLogMapRecordsRuntimePHPBeforeContentExclusion(t *testing.T) {
	rule := "~*^/wp-content/(?!plugins/|themes/|mu-plugins/).*\\.(php|phtml|phar|php[0-9])$ 1;"
	exclusion := "~^/wp-content/ 0;"
	ruleIndex := strings.Index(nginxGlobalLogMapConfig(), rule)
	exclusionIndex := strings.Index(nginxGlobalLogMapConfig(), exclusion)
	if ruleIndex < 0 {
		t.Fatalf("security log map missing runtime PHP rule")
	}
	if exclusionIndex < 0 {
		t.Fatalf("security log map missing wp-content exclusion")
	}
	if ruleIndex > exclusionIndex {
		t.Fatalf("runtime PHP rule must appear before wp-content exclusion")
	}
}

func TestNginxSecurityProbeMapConfigDefinesIndependentVariables(t *testing.T) {
	config := nginxGlobalLogMapConfig()

	for _, want := range []string{
		"map $uri $wp_uri_security_loggable {",
		"map $request_uri $wp_sqli_probe_hit {",
		"geo $wp_security_verified_googlebot_ip {",
		"geo $wp_security_verified_bingbot_ip {",
		"map $http_user_agent $wp_security_claims_googlebot {",
		"map $http_user_agent $wp_security_claims_bingbot {",
		`map "$wp_security_claims_googlebot:$wp_security_verified_googlebot_ip" $wp_fake_googlebot_hit {`,
		`map "$wp_security_claims_bingbot:$wp_security_verified_bingbot_ip" $wp_fake_bingbot_hit {`,
		`map "$wp_fake_googlebot_hit$wp_fake_bingbot_hit" $wp_fake_search_bot_hit {`,
		"map $request_uri $wp_sqli_block_hit {",
		`map "$wp_uri_security_loggable$wp_sqli_probe_hit$wp_sqli_block_hit$wp_fake_search_bot_hit$wp_scan_probe_hit" $wp_security_loggable {`,
	} {
		if !strings.Contains(config, want) {
			t.Fatalf("nginxGlobalLogMapConfig() missing %q", want)
		}
	}

	// 阶段二新增的变量名必须和 rate_limit.go 里 Bot 限流用的变量名完全不同，
	// 否则 Bot 限流关闭时（该文件被删除）或同时启用时会导致 nginx -t 失败。
	for _, forbidden := range []string{"$wp_verified_search_bot_ip", "$wp_search_bot_ua"} {
		if strings.Contains(config, forbidden) {
			t.Fatalf("nginxGlobalLogMapConfig() must not reuse bot rate-limit variable %q", forbidden)
		}
	}
}

func TestNginxSecurityProbeMapConfigSQLiPatterns(t *testing.T) {
	config := nginxSecurityProbeMapConfig()
	for _, want := range []string{
		`"~*^/(?:index\.php)?\?s=[^&]*$" 0;`,
		`"~*^/wp-json/wp/v2/(?:posts|pages)/?\?search=[^&]*$" 0;`,
		`~*union(?:\s|%20|\+)+select 1;`,
		`~*sleep\s*\( 1;`,
		`~*information_schema 1;`,
		// nginx map 里含 { } ; 等特殊字符的模式必须加双引号，否则 nginx -t 会报
		// "unexpected {" 或 "invalid number of the map parameters"，导致
		// EnsureLogMap() 整体回滚、方案 D 阶段二在真实服务器上永远不会生效。
		`"~*0x[0-9a-f]{16,}" 1;`,
		`"~*(?:;|%3b)(?:\s|%20|\+)*(?:drop|insert|update|delete)(?:\s|%20|\+)+" 1;`,
	} {
		if !strings.Contains(config, want) {
			t.Fatalf("nginxSecurityProbeMapConfig() missing %q", want)
		}
	}
}

func TestNginxSecurityProbeMapConfigDisablesFakeBotRuleWhenNoOfficialIPCache(t *testing.T) {
	// 没有初始化数据库时 renderVerifiedSearchBotGeoEntries() 返回空字符串，
	// 等价于官方 IP 段缓存为空（新装/白名单刷新任务尚未跑过）。这种情况下不能
	// 生成 "1:0" -> 1 这条规则，否则每一个真实 Googlebot/Bingbot 都会被判定为伪装。
	config := nginxSecurityProbeMapConfig()
	if strings.Contains(config, `"1:0" 1;`) {
		t.Fatalf("nginxSecurityProbeMapConfig() must not enable the fake-bot rule when the official IP cache is empty:\n%s", config)
	}
	if !strings.Contains(config, "geo $wp_security_verified_googlebot_ip {") {
		t.Fatal("nginxSecurityProbeMapConfig() missing split googlebot geo block even with empty IP cache")
	}
}

func TestNginxSecurityProbeMapConfigEnablesFakeBotRulePerCachedProvider(t *testing.T) {
	openTestDB(t)
	if _, err := database.GetDB().Exec(`UPDATE security_settings SET svalue = ? WHERE skey = 'googlebot_ips'`, "66.249.64.0/19"); err != nil {
		t.Fatalf("seed googlebot_ips: %v", err)
	}
	if _, err := database.GetDB().Exec(`UPDATE security_settings SET svalue = '' WHERE skey = 'bingbot_ips'`); err != nil {
		t.Fatalf("clear bingbot_ips: %v", err)
	}

	config := nginxSecurityProbeMapConfig()
	googleMapStart := strings.Index(config, `map "$wp_security_claims_googlebot:$wp_security_verified_googlebot_ip" $wp_fake_googlebot_hit {`)
	bingMapStart := strings.Index(config, `map "$wp_security_claims_bingbot:$wp_security_verified_bingbot_ip" $wp_fake_bingbot_hit {`)
	if googleMapStart < 0 || bingMapStart < 0 {
		t.Fatalf("missing split fake bot maps:\n%s", config)
	}
	googleMap := config[googleMapStart:bingMapStart]
	bingMapEnd := strings.Index(config[bingMapStart:], `map "$wp_fake_googlebot_hit$wp_fake_bingbot_hit"`)
	if bingMapEnd < 0 {
		t.Fatalf("missing combined fake bot map:\n%s", config)
	}
	bingMap := config[bingMapStart : bingMapStart+bingMapEnd]

	if !strings.Contains(googleMap, `"1:0" 1;`) {
		t.Fatalf("googlebot fake rule should be enabled when google ranges are cached:\n%s", googleMap)
	}
	if strings.Contains(bingMap, `"1:0" 1;`) {
		t.Fatalf("bingbot fake rule must stay disabled when bing ranges are not cached:\n%s", bingMap)
	}
}

func TestNginxSiteSecurityHeadersAndSecurityTxt(t *testing.T) {
	for _, kind := range []string{"wordpress", "php"} {
		for _, tls := range []bool{false, true} {
			for _, cache := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/tls=%t/cache=%t", kind, tls, cache), func(t *testing.T) {
					checkSiteSecurityTemplate(t, kind, tls, cache)
				})
			}
		}
	}
}

func checkSiteSecurityTemplate(t *testing.T, kind string, tls, cache bool) {
	const hsts = `add_header Strict-Transport-Security "max-age=31536000; includeSubDomains" always;`
	const securityLocation = `location ~ ^/\.well-known/security\.txt$ {`
	const hiddenLocation = `location ~ /\. {`
	server, err := NewTemplateEngine(t.TempDir()).RenderNginxConfig(&NginxSiteData{
		Domain: "example.org", ServerNames: "example.org", WebRoot: "/srv/site/public",
		SiteType: kind, UseSSL: tls, FCacheEnabled: cache, FCacheTTL: 300,
	})
	if err != nil {
		t.Fatal(err)
	}
	if tls {
		redirect, https, ok := strings.Cut(server, "\n}\n\nserver {")
		if !ok || strings.Contains(redirect, "Strict-Transport-Security") || strings.Contains(redirect, securityLocation) {
			t.Fatal("HTTP redirect server should not serve security.txt or HSTS directly")
		}
		server = https
	}
	location := func(start string) string {
		t.Helper()
		_, rest, ok := strings.Cut(server, start)
		body, _, closed := strings.Cut(rest, "\n    }")
		if !ok || !closed || strings.Count(server, start) != 1 {
			t.Fatalf("expected one complete %s", start)
		}
		return body
	}
	txt := location(securityLocation)
	for _, want := range []string{"types { }", "default_type text/plain;", "charset utf-8;", "try_files $uri =404;"} {
		if !strings.Contains(txt, want) {
			t.Errorf("security.txt location missing %s", want)
		}
	}
	if !strings.Contains(server, "root /srv/site/public;") || !strings.Contains(location(hiddenLocation), "return 404;") ||
		strings.Index(server, securityLocation) > strings.Index(server, hiddenLocation) {
		t.Error("security.txt must use the site root and precede the dotfile deny")
	}
	php := location(`location ~ \.php$ {`)
	static := location(`location ~* \.(js|css|`)
	if strings.Contains(php, "add_header X-FastCGI-Cache") != cache || !strings.Contains(static, `add_header Cache-Control "public, immutable";`) {
		t.Error("cache header behavior changed")
	}
	prefix, _, _ := strings.Cut(server, "location ")
	check := func(scope, block string, want bool) {
		if strings.Contains(block, hsts) != want || strings.Count(block, "Strict-Transport-Security") > 1 {
			t.Errorf("%s: expected explicit HSTS = %t", scope, want)
		}
	}
	check("server", prefix, tls)
	check("cached PHP", php, tls && cache)
	check("static", static, tls)
	check("security.txt", txt, false) // Inherits the server header.
}
