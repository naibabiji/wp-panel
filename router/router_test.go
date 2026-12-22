package router

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/naibabiji/wp-panel/executor"
	"github.com/naibabiji/wp-panel/i18n"
)

var pageTemplates = map[string]string{
	"login.html":                   "",
	"dashboard.html":               "dashboard_content",
	"websites.html":                "websites_content",
	"site_migration.html":          "site_migration_content",
	"wordpress_overview.html":      "wordpress_overview_content",
	"website_new.html":             "websites_new_content",
	"website_proxy.html":           "website_proxy_content",
	"website_portable_import.html": "website_portable_import_content",
	"website_detail.html":          "websites_detail_content",
	"wordpress_site_detail.html":   "wordpress_site_detail_content",
	"databases.html":               "databases_content",
	"database_detail.html":         "database_detail_content",
	"ai_diagnostics.html":          "ai_diagnostics_content",
	"log_analysis.html":            "log_analysis_content",
	"cron.html":                    "cron_content",
	"backups.html":                 "backups_content",
	"remote_backup_settings.html":  "remote_backup_settings_content",
	"firewall.html":                "firewall_content",
	"files.html":                   "files_content",
	"security.html":                "security_content",
	"settings.html":                "settings_content",
	"alert.html":                   "alert_content",
	"extension.html":               "extensions_content",
	"software.html":                "software_content",
	"help.html":                    "help_content",
}

func TestPageTemplatesRender(t *testing.T) {
	for page, content := range pageTemplates {
		t.Run(page, func(t *testing.T) {
			if output := renderPage(t, page, content); len(output) == 0 {
				t.Fatalf("render %s: empty output", page)
			}
		})
	}
}

func TestLogAnalysisPageIncludesContent(t *testing.T) {
	output := renderPage(t, "log_analysis.html", "log_analysis_content")
	if !bytes.Contains(output, []byte(`x-data="logAnalysisPage()"`)) {
		t.Fatal("rendered log analysis page is missing its content template")
	}
}

func TestDashboardHistorySupportsHorizontalZoom(t *testing.T) {
	output := renderPage(t, "dashboard.html", "dashboard_content")
	for _, required := range [][]byte{
		[]byte(`type="range" min="1" max="12"`),
		[]byte(`x-model.number="zoom"`),
		[]byte(`width: (zoom * 100) + '%'`),
		[]byte(`@click="zoom = 1; $nextTick(() => setTrendChartScale())"`),
		[]byte(`class="overflow-x-auto pb-2"`),
		[]byte(`style="height: 320px"`),
		[]byte(`style="height: 220px"`),
		[]byte(`maintainAspectRatio: false`),
		[]byte(`devicePixelRatio: safeTrendDPR`),
		[]byte(`30000 / width`),
		[]byte(`16000000 / (width * height)`),
	} {
		if !bytes.Contains(output, required) {
			t.Fatalf("dashboard history zoom control missing %q", required)
		}
	}
}

func TestSettingsShowsBlockedUpdateWhenRemovalNamesAreUnknown(t *testing.T) {
	output := renderPage(t, "settings.html", "settings_content")
	for _, required := range [][]byte{
		[]byte(`this.removalOpen = status.status === 'blocked'`),
		[]byte(`settings.system_update_removal_unknown`),
		[]byte(`this.removalPackages.length > 0`),
	} {
		if !bytes.Contains(output, required) {
			t.Fatalf("settings removal fallback missing %q", required)
		}
	}
}

func TestSettingsRootPasswordUsesModalAndSecureGenerator(t *testing.T) {
	output := renderPage(t, "settings.html", "settings_content")
	for _, required := range [][]byte{
		[]byte(`x-show="rootPassword.open"`),
		[]byte(`@click="openRootPasswordModal()"`),
		[]byte(`crypto.getRandomValues(value)`),
		[]byte(`while (password.length < 24)`),
		[]byte(`navigator.clipboard.writeText(this.rootPassword.newPassword)`),
		[]byte(`class="btn-secondary shrink-0 text-sm"`),
	} {
		if !bytes.Contains(output, required) {
			t.Fatalf("root password modal is missing %q", required)
		}
	}
	for _, model := range [][]byte{
		[]byte(`x-model="rootPassword.currentPanel"`),
		[]byte(`x-model="rootPassword.newPassword"`),
		[]byte(`x-model="rootPassword.confirmPassword"`),
	} {
		if count := bytes.Count(output, model); count != 1 {
			t.Fatalf("root password input %q rendered %d times; expected modal only", model, count)
		}
	}

	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not available")
	}
	scripts := regexp.MustCompile(`(?s)<script>(.*?)</script>`).FindAllSubmatch(output, -1)
	var pageScript []byte
	for _, script := range scripts {
		if bytes.Contains(script[1], []byte("function panelSettings()")) {
			pageScript = script[1]
			break
		}
	}
	if len(pageScript) == 0 {
		t.Fatal("settings page script not found")
	}
	harness := []byte(`
function t(key) { return key; }
function showToast() {}
const settings = panelSettings();
for (let i = 0; i < 100; i++) {
    settings.generateRootPassword();
    const password = settings.rootPassword.newPassword;
    if (password.length !== 24) throw new Error('generated password length is not 24');
    if (!/[A-Z]/.test(password) || !/[a-z]/.test(password) || !/[0-9]/.test(password) || !/[!@#$%^&*_+=-]/.test(password)) {
        throw new Error('generated password is missing a required character group');
    }
    if (/[:\n\r\0]/.test(password)) throw new Error('generated password contains a forbidden character');
    if (settings.rootPassword.confirmPassword !== password) throw new Error('confirmation password was not synchronized');
}
settings.timezone = 'UTC';
settings.autoUpdate.enabled = true;
settings.autoUpdate.lastCheck = '2026-10-08T12:00:00Z';
settings.autoUpdate.lastAttempt = '2026-10-08T12:05:00Z';
settings.autoUpdate.lastStatus = 'failed';
settings.autoUpdate.lastStage = 'fetch_release';
let nextCheck = settings.nextAutoUpdateCheck();
if (nextCheck !== '2026-10-08 12:30:00') {
    throw new Error('fetch failure did not show a 30-minute retry');
}
settings.autoUpdate.lastStage = 'health_check';
nextCheck = settings.nextAutoUpdateCheck();
if (nextCheck !== '2026-10-09 12:05:00') {
    throw new Error('installation failure did not show a 24-hour cooldown from the last attempt');
}
`)
	testScript := append(append([]byte{}, pageScript...), harness...)
	scriptPath := filepath.Join(t.TempDir(), "settings-root-password.js")
	if err := os.WriteFile(scriptPath, testScript, 0600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(node, scriptPath).CombinedOutput(); err != nil {
		t.Fatalf("root password generator behavior failed: %v\n%s", err, output)
	}
}

func TestSettingsGroupsRelatedCards(t *testing.T) {
	source, err := os.ReadFile("../templates/settings.html")
	if err != nil {
		t.Fatal(err)
	}
	panelTitle := bytes.Index(source, []byte(`settings.panel_title`))
	basicAuth := bytes.Index(source, []byte(`settings.basic_auth_title`))
	updateManagement := bytes.Index(source, []byte(`settings.update_management`))
	panelVersion := bytes.Index(source, []byte(`settings.panel_version`))
	systemUpdates := bytes.Index(source, []byte(`settings.system_updates`))
	wpPackage := bytes.Index(source, []byte(`settings.wp_package"`))
	if panelTitle < 0 || basicAuth < 0 || panelTitle > basicAuth {
		t.Fatal("panel title is not grouped with panel account settings")
	}
	if updateManagement < 0 || panelVersion < updateManagement || systemUpdates < panelVersion || wpPackage < systemUpdates {
		t.Fatal("update management and WordPress package cards are not in the expected second-row order")
	}
	if count := bytes.Count(source, []byte(`grid grid-cols-1 md:grid-cols-2 gap-8 mb-6`)); count != 2 {
		t.Fatalf("settings page has %d primary two-column rows; want 2", count)
	}
}

func TestSettingsAutoUpdateUsesSingleStableReleasePolicy(t *testing.T) {
	source, err := os.ReadFile("../templates/settings.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range [][]byte{
		[]byte(`panel_auto_update_mode: 'all_stable'`),
		[]byte(`autoUpdate.mode === 'patch_only_reconfirm'`),
		[]byte(`settings.auto_update_reconfirm_required`),
		[]byte(`nextAutoUpdateCheck()`),
		[]byte(`panel_auto_update_last_check_at`),
	} {
		if !bytes.Contains(source, expected) {
			t.Fatalf("settings auto-update UI is missing %s", expected)
		}
	}
	if bytes.Contains(source, []byte(`<option value="patch_only">`)) || bytes.Contains(source, []byte(`<option value="all_stable">`)) {
		t.Fatal("settings page still exposes an automatic update mode selector")
	}
}

func TestLogAnalysisExplainsServerTrafficMetrics(t *testing.T) {
	template, err := os.ReadFile("../templates/log_analysis.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range [][]byte{
		[]byte(`log_analysis.requests_help`),
		[]byte(`log_analysis.unique_ips_help`),
		[]byte(`statusCount('444')`),
		[]byte(`identifiedBotRequests()`),
		[]byte(`log_analysis.traffic_explanation`),
	} {
		if !bytes.Contains(template, required) {
			t.Fatalf("log analysis traffic explanation missing %q", required)
		}
	}
	if bytes.Contains(template, []byte(`report.security_request_count`)) {
		t.Fatal("security log records must not be presented as the HTTP 444 rejection count")
	}
}

func TestLogAnalysisTrafficMetricCalculations(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not available")
	}
	rendered := renderPage(t, "log_analysis.html", "log_analysis_content")
	scripts := regexp.MustCompile(`(?s)<script>(.*?)</script>`).FindAllSubmatch(rendered, -1)
	var pageScript []byte
	for _, script := range scripts {
		if bytes.Contains(script[1], []byte("function logAnalysisPage()")) {
			pageScript = script[1]
			break
		}
	}
	if len(pageScript) == 0 {
		t.Fatal("log analysis page script not found")
	}
	harness := []byte(`
function t(key, params = {}) { return key + '|' + JSON.stringify(params); }
const page = logAnalysisPage();
(async()=>{
    const view=logAnalysisPage();
    let resolveOld;
    global.api=path=>path==='/log-analysis/81'?new Promise(resolve=>{resolveOld=resolve}):Promise.resolve({data:[]});
    view.siteID='1';
    const pending=view.loadJob(81);
    view.siteID='-2';
    view.changeSite();
    view.job={domain:'B'}; view.report={access_requests:12};
    resolveOld({data:{domain:'A',status:'completed',local_report:{}}});
    await pending;
    if(view.job.domain!=='B' || view.report.access_requests!==12)throw Error('late report replaced proxy results');
})().catch(e=>{console.error(e);process.exitCode=1});
page.report = null;
if (page.statusCount('444') !== 0 || page.identifiedBotRequests() !== 0) throw new Error('null report fallback failed');
page.report = { access_requests: 20, unique_ips: 8, status_codes: null, bots: null };
if (page.statusCount('444') !== 0 || page.identifiedBotRequests() !== 0) throw new Error('null collection fallback failed');
if (page.categoryPercent(5) !== 25 || page.hasTrafficCategories()) throw new Error('legacy category fallback failed');
page.report = { access_requests: 0, classification_version: 1, traffic_categories: [] };
if (page.categoryPercent(5) !== 0 || !page.hasTrafficCategories()) throw new Error('empty classified report failed');
page.report = {
    access_requests: 20,
    unique_ips: 8,
    classification_version: 1,
    traffic_categories: [{ key: 'page_like', count: 5 }],
    status_codes: [{ name: '200', count: 12 }, { name: '444', count: 7 }],
    bots: [
        { verification: 'verified', count: 3 },
        { verification: 'fake', count: 2 },
        { verification: 'unverified', count: 4 },
        { verification: 'unknown', count: '5' }
    ]
};
if (page.statusCount('444') !== 7) throw new Error('HTTP 444 lookup failed');
if (page.identifiedBotRequests() !== 14) throw new Error('bot aggregation omitted a verification state');
if (page.categoryPercent(5) !== 25 || page.shareText(5) !== '25.0%') throw new Error('category percentage failed');
if (!page.hasTrafficCategories()) throw new Error('classified report was treated as legacy');
if (page.categoryLabel('page_like') !== 'log_analysis.category_page_like|{}') throw new Error('category label failed');
if (page.categoryColor('page_like') !== 'bg-green-500') throw new Error('category color failed');
const explanation = page.trafficExplanation();
for (const expected of ['"requests":20', '"ips":8', '"blocked":7', '"bots":14']) {
    if (!explanation.includes(expected)) throw new Error('traffic explanation missing ' + expected);
}
`)
	testScript := append(append([]byte{}, pageScript...), harness...)
	scriptPath := filepath.Join(t.TempDir(), "log-analysis-metrics.js")
	if err := os.WriteFile(scriptPath, testScript, 0600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(node, scriptPath).CombinedOutput(); err != nil {
		t.Fatalf("log analysis traffic metric behavior failed: %v\n%s", err, output)
	}
}

func TestAlertWebhookUsesConfigurationAsEnablement(t *testing.T) {
	page, err := os.ReadFile("../templates/alert.html")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(page, []byte("webhook_enabled")) {
		t.Fatal("Webhook settings should not expose a separate enable flag")
	}
	for _, expected := range [][]byte{[]byte(`webhook_channel: 'wecom'`), []byte(`webhook_url: ''`), []byte(`api('/alert/settings', { method: 'PUT'`)} {
		if !bytes.Contains(page, expected) {
			t.Fatalf("Webhook settings are missing %q", expected)
		}
	}
}

func TestAlertLogKeepsMetadataColumnsReadable(t *testing.T) {
	page, err := os.ReadFile("../templates/alert.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range [][]byte{
		[]byte(`table-fixed w-full min-w-[860px]`),
		[]byte(`w-44 py-2 pr-3 text-left whitespace-nowrap`),
		[]byte(`class="py-2 pr-3 align-top text-sm text-gray-300" style="white-space: normal; overflow-wrap: anywhere;" x-text="typeLabel(l.alert_type)"`),
		[]byte(`py-2 whitespace-nowrap`),
		[]byte(`style="white-space: normal; overflow-wrap: anywhere;" x-text="l.message"`),
		[]byte(`x-show="l.attribution"`),
		[]byte(`style="white-space: pre-line; overflow-wrap: anywhere;" x-text="l.attribution"`),
	} {
		if !bytes.Contains(page, expected) {
			t.Fatalf("alert log table is missing %q", expected)
		}
	}
	if bytes.Contains(page, []byte(`text-gray-300 whitespace-nowrap" x-text="typeLabel(l.alert_type)"`)) {
		t.Fatal("alert type must wrap inside its fixed column instead of overlapping the level column")
	}
}

func TestFeatureSettingsAreSeparatedFromPanelSettings(t *testing.T) {
	settings, err := os.ReadFile("../templates/settings.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, unexpected := range [][]byte{[]byte(`api('/ai/settings`), []byte(`remoteBackup()`)} {
		if bytes.Contains(settings, unexpected) {
			t.Fatalf("settings page still contains separated feature settings %q", unexpected)
		}
	}

	aiPage, err := os.ReadFile("../templates/ai_diagnostics.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range [][]byte{[]byte(`@click="openAISettings()"`), []byte(`api('/ai/settings`), []byte(`api('/ai/test`)} {
		if !bytes.Contains(aiPage, expected) {
			t.Fatalf("AI diagnostics settings modal is missing %q", expected)
		}
	}

	backups, err := os.ReadFile("../templates/backups.html")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(backups, []byte(`/backups/remote-settings`)) {
		t.Fatal("backup overview is missing the remote settings entry")
	}
}

func TestContentTemplatesRender(t *testing.T) {
	contents := []string{
		"dashboard_content", "websites_content", "site_migration_content", "wordpress_overview_content", "websites_new_content", "website_proxy_content",
		"websites_detail_content", "wordpress_site_detail_content", "databases_content", "database_detail_content", "ai_diagnostics_content", "log_analysis_content", "cron_content", "backups_content", "remote_backup_settings_content", "firewall_content",
		"files_content", "security_content", "settings_content",
		"alert_content", "extensions_content", "software_content", "help_content",
	}
	for _, content := range contents {
		t.Run(content, func(t *testing.T) {
			tmpl := parseTemplates(t)
			var output bytes.Buffer
			if err := tmpl.ExecuteTemplate(&output, content, testPageData("")); err != nil {
				t.Fatalf("render %s: %v", content, err)
			}
		})
	}
}

func TestSiteMigrationPageIncludesContent(t *testing.T) {
	output := renderPage(t, "site_migration.html", "site_migration_content")
	if !bytes.Contains(output, []byte(`x-data="siteMigrationPairing()"`)) || !bytes.Contains(output, []byte(`api('/site-migration/peers')`)) {
		t.Fatal("rendered site migration page is missing its content template")
	}
	for _, expected := range [][]byte{
		[]byte(`window.setInterval(() => this.refreshTasks(), 3000)`),
		[]byte(`x-for="task in visibleTasks()"`),
		[]byte(`taskProgress(task)`),
		[]byte(`task.stage === 'publishing'`),
		[]byte(`task.transfer_speed_bps`),
		[]byte(`site_migration.progress_receiving_speed`),
		[]byte(`site_migration.progress_sending_speed`),
		[]byte(`site_migration.progress_extracting`),
		[]byte(`site_migration.progress_remote_extracting`),
		[]byte(`this.selectedPeer = pkg.peer_id`),
		[]byte(`peerMatchesPackage(peer, pkg)`),
		[]byte(`this.preflightResult.conflicts.length === 0`),
		[]byte(`site_migration.estimate_summary`),
		[]byte(`:disabled="site.status !== 'active'"`),
		[]byte(`toggleAllSites()`),
		[]byte(`showPairing || pairedPeers().length === 0`),
		[]byte(`site_migration.add_receiving_server`),
		[]byte(`max-h-72 overflow-y-auto`),
		[]byte(`task.remote_backup_reconfigure && task.source_decision_pending`),
		[]byte(`!task.source_decision_pending && !taskNeedsCleanup(task)`),
		[]byte(`task.direction === 'target' && taskNeedsCleanup(task)`),
		[]byte(`site_migration.cancel_migration_confirm`),
		[]byte(`taskPeerAddress(task)`),
		[]byte(`localPanelAddress()`),
		[]byte(`peerStatusLabel(peer)`),
		[]byte(`taskProgressPercent(task)`),
		[]byte(`taskProgressColor(task)`),
	} {
		if !bytes.Contains(output, expected) {
			t.Fatalf("rendered site migration page is missing live progress behavior %q", expected)
		}
	}
	tasksPanel := bytes.Index(output, []byte(`x-show="visibleTasks().length > 0"`))
	roleSelector := bytes.Index(output, []byte(`@click="role = 'source'"`))
	if tasksPanel < 0 || roleSelector < 0 || tasksPanel > roleSelector {
		t.Fatal("active migration tasks must appear before setup controls")
	}
	if bytes.Contains(output, []byte(`publishing_target`)) {
		t.Fatal("rendered site migration page uses a target publishing stage that the backend never writes")
	}
	if bytes.Contains(output, []byte(`x-text="peer.status"`)) {
		t.Fatal("panel connections must not expose the internal peer status value")
	}
	if !bytes.Contains(output, []byte(`role="progressbar"`)) || bytes.Contains(output, []byte(`border-t border-gray-700/70`)) {
		t.Fatal("migration task divider must render as a stage progress bar")
	}
	if bytes.Contains(output, []byte(`xl:sticky xl:top-6`)) {
		t.Fatal("panel connections must be grouped with the receiving-server card")
	}
	if bytes.Contains(output, []byte(`readyToStart() { return this.selectedSiteIDs.length > 0 && this.preflightResult && this.estimateResult`)) {
		t.Fatal("start migration can be enabled without confirming an empty conflict list")
	}
	receiving := bytes.Index(output, []byte(`task.stage === 'transferring_files'`))
	sourceFallback := bytes.Index(output, []byte(`task.direction === 'source') return t('site_migration.progress_preparing_source')`))
	if receiving < 0 || sourceFallback < 0 || sourceFallback < receiving {
		t.Fatal("source task fallback hides the receiving panel's authoritative progress")
	}
	if !bytes.Contains(output, []byte(`task.direction === 'source' ? 'site_migration.progress_preparing_source' : 'site_migration.progress_receiving'`)) {
		t.Fatal("source database preparation must not be presented as receiving data")
	}
	if bytes.Contains(output, []byte(`confirm(t('site_migration.`)) || bytes.Contains(output, []byte(`confirm(t('website.delete_confirm`)) {
		t.Fatal("site migration actions must use the panel confirmation modal instead of the browser confirm dialog")
	}
}

func TestRenderedPageScriptsParse(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not available")
	}

	scriptPattern := regexp.MustCompile(`(?s)<script>(.*?)</script>`)
	for page, content := range pageTemplates {
		t.Run(page, func(t *testing.T) {
			rendered := renderPage(t, page, content)
			for index, script := range scriptPattern.FindAllSubmatch(rendered, -1) {
				if len(bytes.TrimSpace(script[1])) == 0 {
					continue
				}
				scriptPath := filepath.Join(t.TempDir(), fmt.Sprintf("%s-%d.js", page, index))
				if err := os.WriteFile(scriptPath, script[1], 0600); err != nil {
					t.Fatal(err)
				}
				if output, err := exec.Command(node, "--check", scriptPath).CombinedOutput(); err != nil {
					t.Fatalf("%s inline script %d: invalid JavaScript: %v\n%s", page, index+1, err, output)
				}
			}
		})
	}
}

func TestAIDevelopmentForceRetryStartsAfterOuterBusyCleanup(t *testing.T) {
	page := string(renderPage(t, "website_detail.html", "websites_detail_content"))
	start := strings.Index(page, "async enableAIDevelopment(force, skipEnableConfirm = false)")
	end := strings.Index(page[start:], "async downloadAIDevelopmentCredential(repairSSH = false)")
	if start < 0 || end < 0 {
		t.Fatal("AI development enable function missing")
	}
	body := page[start : start+end]
	cleanup := strings.Index(body, "} finally {")
	retry := strings.Index(body, "if (retryForce) return this.enableAIDevelopment(true)")
	if cleanup < 0 || retry < cleanup {
		t.Fatal("forced retry can be cleared by the outer finally")
	}
	if !strings.Contains(body, "e.errorCode === 'ai_development_ssh_pubkey_repair_required'") || strings.Contains(body, "e.code === 'ai_development_ssh_pubkey_repair_required'") {
		t.Fatal("AI SSH repair confirmation must use the normalized API errorCode")
	}
}

func TestWebsiteMaintenanceUsesSinglePasswordField(t *testing.T) {
	page := renderPage(t, "website_detail.html", "websites_detail_content")
	if got := bytes.Count(page, []byte(`x-model="maintenancePasswordInput"`)); got != 1 {
		t.Fatalf("maintenance password field count = %d, want 1", got)
	}
	for _, obsolete := range [][]byte{
		[]byte("maintenanceSavedPassword"),
		[]byte(`x-ref="maintenancePassword"`),
	} {
		if bytes.Contains(page, obsolete) {
			t.Fatalf("rendered page still contains obsolete maintenance password state %q", obsolete)
		}
	}
	if !bytes.Contains(page, []byte(`password: this.maintenancePasswordInput`)) {
		t.Fatal("maintenance settings do not submit the unified password field")
	}
}

func TestWebsiteLogRoutesRegistered(t *testing.T) {
	source, err := os.ReadFile("router.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{
		`protected.GET("/api/websites/:id/log-files", websiteHandler.ListLogFiles)`,
		`protected.GET("/api/websites/:id/logs/download", websiteHandler.DownloadLogFile)`,
	} {
		if !bytes.Contains(source, []byte(route)) {
			t.Fatalf("router.go missing route %s", route)
		}
	}
}

func TestWebsiteProtectionRoutesRegistered(t *testing.T) {
	source, err := os.ReadFile("router.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{
		`protected.PUT("/api/websites/:id/file-editor", websiteHandler.SetFileEditingProtection)`,
		`protected.PUT("/api/websites/:id/file-lock", websiteHandler.SetFileLock)`,
		`protected.GET("/api/websites/:id/file-lock/preview", websiteHandler.PreviewFileLock)`,
	} {
		if !bytes.Contains(source, []byte(route)) {
			t.Fatalf("router.go missing route %s", route)
		}
	}
}

func TestWPInventoryRoutesRegistered(t *testing.T) {
	source, err := os.ReadFile("router.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{
		`protected.GET("/api/websites/:id/wp-inventory", wpInventoryHandler.Summary)`,
		`protected.POST("/api/websites/:id/wp-inventory/refresh", wpInventoryHandler.Refresh)`,
		`protected.GET("/api/websites/:id/wp-inventory/tasks/:task_id", wpInventoryHandler.Task)`,
		`protected.GET("/api/websites/:id/wp-inventory/components", wpInventoryHandler.Components)`,
		`protected.GET("/api/websites/:id/wp-inventory/updates", wpInventoryHandler.Updates)`,
	} {
		if !bytes.Contains(source, []byte(route)) {
			t.Fatalf("router.go missing protected inventory route %s", route)
		}
	}
}

func TestWPCoreUpdateRoutesRegisteredOnProtectedGroup(t *testing.T) {
	source, err := os.ReadFile("router.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{
		`protected.GET("/api/websites/:id/wp-core-update/preview", wpCoreUpdateHandler.Preview)`,
		`protected.POST("/api/websites/:id/wp-core-update/confirm", wpCoreUpdateHandler.Confirm)`,
		`protected.GET("/api/websites/:id/wp-core-update/tasks/latest", wpCoreUpdateHandler.LatestTask)`,
		`protected.GET("/api/websites/:id/wp-core-update/tasks/:task_id", wpCoreUpdateHandler.Task)`,
	} {
		if !bytes.Contains(source, []byte(route)) {
			t.Fatalf("missing protected route %s", route)
		}
	}
}

func TestRootPasswordRouteRegisteredOnProtectedGroup(t *testing.T) {
	source, err := os.ReadFile("router.go")
	if err != nil {
		t.Fatal(err)
	}
	route := []byte(`protected.POST("/api/settings/root-password", settingsHandler.UpdateRootPassword)`)
	if !bytes.Contains(source, route) {
		t.Fatalf("missing protected route %s", route)
	}
}

func TestWPCoreUpdateHandlerKeepsNilInterfaceWhenConstructionFails(t *testing.T) {
	handler := newWPCoreUpdateHandler(nil, "")
	if handler == nil || handler.Service != nil {
		t.Fatalf("failed construction left a typed nil service: %#v", handler)
	}
}

func TestWPPluginUpdateRoutesRegisteredOnProtectedGroup(t *testing.T) {
	source, err := os.ReadFile("router.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{
		`protected.GET("/api/websites/:id/wp-plugin-update/preview", wpPluginUpdateHandler.Preview)`,
		`protected.POST("/api/websites/:id/wp-plugin-update/confirm", wpPluginUpdateHandler.Confirm)`,
		`protected.GET("/api/websites/:id/wp-plugin-update/tasks/latest", wpPluginUpdateHandler.LatestTask)`,
		`protected.GET("/api/websites/:id/wp-plugin-update/tasks/:task_id", wpPluginUpdateHandler.Task)`,
	} {
		if !bytes.Contains(source, []byte(route)) {
			t.Fatalf("missing protected route %s", route)
		}
	}
}

func TestWPPluginUpdateHandlerKeepsNilInterfaceWhenConstructionFails(t *testing.T) {
	handler := newWPPluginUpdateHandler(nil, "")
	if handler == nil || handler.Service != nil {
		t.Fatalf("failed construction left a typed nil service: %#v", handler)
	}
}

func TestWPThemeUpdateRoutesRegisteredOnProtectedGroup(t *testing.T) {
	source, err := os.ReadFile("router.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{
		`protected.GET("/api/websites/:id/wp-theme-update/preview", wpThemeUpdateHandler.Preview)`,
		`protected.POST("/api/websites/:id/wp-theme-update/confirm", wpThemeUpdateHandler.Confirm)`,
		`protected.GET("/api/websites/:id/wp-theme-update/tasks/latest", wpThemeUpdateHandler.LatestTask)`,
		`protected.GET("/api/websites/:id/wp-theme-update/tasks/:task_id", wpThemeUpdateHandler.Task)`,
	} {
		if !bytes.Contains(source, []byte(route)) {
			t.Fatalf("missing protected route %s", route)
		}
	}
}

func TestWPThemeUpdateHandlerKeepsNilInterfaceWhenConstructionFails(t *testing.T) {
	handler := newWPThemeUpdateHandler(nil, "")
	if handler == nil || handler.Service != nil {
		t.Fatalf("failed construction left a typed nil service: %#v", handler)
	}
}

func TestWPFleetOverviewRouteRegistered(t *testing.T) {
	source, err := os.ReadFile("router.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range [][]byte{
		[]byte(`protected.GET("/api/wp-fleet/overview", wpFleetOverviewHandler.Overview)`),
		[]byte(`protected.POST("/api/wp-fleet/inventory-refresh", wpFleetOverviewHandler.RefreshAll)`),
		[]byte(`protected.PUT("/api/websites/:id/wp-update-checks", websiteHandler.SetWPUpdateChecks)`),
	} {
		if !bytes.Contains(source, route) {
			t.Fatalf("router.go missing protected fleet route %s", route)
		}
	}
}

func TestLoginRouteUsesCSRFMiddleware(t *testing.T) {
	source, err := os.ReadFile("router.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(source, []byte(`panelGroup.POST("/api/auth/login", middleware.CSRF(), func(c *gin.Context)`)) {
		t.Fatal("login route is missing CSRF middleware")
	}
}

func TestWPFleetOverviewPanelIsIsolatedAndWired(t *testing.T) {
	websites, err := os.ReadFile("../templates/websites.html")
	if err != nil {
		t.Fatal(err)
	}
	panel, err := os.ReadFile("../templates/wp_fleet_overview.html")
	if err != nil {
		t.Fatal(err)
	}
	overviewPage, err := os.ReadFile("../templates/wordpress_overview.html")
	if err != nil {
		t.Fatal(err)
	}
	call := []byte(`{{template "wp_fleet_overview" .}}`)
	if count := bytes.Count(websites, call); count != 0 {
		t.Fatalf("websites fleet overview template calls = %d, want 0", count)
	}
	if count := bytes.Count(overviewPage, call); count != 1 {
		t.Fatalf("WordPress overview fleet template calls = %d, want 1", count)
	}
	for _, required := range [][]byte{
		[]byte(`api('/websites')`),
		[]byte(`websites: []`),
		[]byte(`fetchList()`),
	} {
		if !bytes.Contains(websites, required) {
			t.Fatalf("websites template is missing restored list behavior %q", required)
		}
	}
	for _, forbidden := range [][]byte{
		[]byte(`function wpFleetOverview()`),
		[]byte(`/wp-fleet/overview`),
		[]byte(`healthFilter`),
		[]byte(`inventoryFilter`),
	} {
		if bytes.Contains(websites, forbidden) {
			t.Fatalf("websites template contains fleet implementation %q", forbidden)
		}
	}
	for _, required := range [][]byte{
		[]byte(`{{define "wp_fleet_overview"}}`),
		[]byte(`function wpFleetOverview()`),
		[]byte(`x-data="wpFleetOverview()"`),
		[]byte(`wordpressOnlyOverview(response.data)`),
		[]byte(`site.site_type === 'wordpress'`),
		[]byte(`overview.sites.length > 10`),
	} {
		if !bytes.Contains(panel, required) {
			t.Fatalf("fleet overview panel is missing %q", required)
		}
	}
	for _, forbidden := range [][]byte{
		[]byte(`reloadOverview`),
		[]byte(`wp_fleet.reload`),
		[]byte(`function toggleStatus(`),
		[]byte(`function reinstallWP(`),
		[]byte(`function deleteSite(`),
		[]byte(`{{template "base" .}}`),
		[]byte(`siteTypeFilter`),
		[]byte(`filter_php`),
		[]byte(`@click="toggleStatus(site)"`),
		[]byte(`@click="reinstallWP(site)"`),
		[]byte(`@click="deleteSite(site)"`),
	} {
		if bytes.Contains(panel, forbidden) {
			t.Fatalf("fleet overview panel contains duplicated write behavior %q", forbidden)
		}
	}
	rendered := renderPage(t, "wordpress_overview.html", "wordpress_overview_content")
	if !bytes.Contains(rendered, []byte(`function wpFleetOverview()`)) {
		t.Fatal("rendered WordPress overview page is missing the fleet overview component")
	}
}

func TestWebsiteListShowsSeparateMonitoringColumns(t *testing.T) {
	websites, err := os.ReadFile("../templates/websites.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range [][]byte{
		[]byte(`{{t .Lang "website.online_monitoring"}}`),
		[]byte(`{{t .Lang "website.anomaly_monitoring"}}`),
		[]byte(`site.anomaly_monitoring_applicable`),
		[]byte(`site.anomaly_monitoring_enabled`),
		[]byte(`t('website.not_applicable')`),
		[]byte(`colspan="12"`),
		[]byte(`transition-colors hover:bg-gray-700/40`),
	} {
		if !bytes.Contains(websites, required) {
			t.Fatalf("websites template missing %q", required)
		}
	}
	if bytes.Contains(websites, []byte(`{{t .Lang "website.monitoring"}}`)) {
		t.Fatal("website list still uses the ambiguous combined monitoring heading")
	}
}

func TestWebsiteListShowsStatusTaskMessage(t *testing.T) {
	websites, err := os.ReadFile("../templates/websites.html")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(websites, []byte(`showToast(resp.data?.message || t('common.operation_success'), 'success')`)) {
		t.Fatal("website status action does not display the task result message")
	}
	if !bytes.Contains(websites, []byte(`if (status === 'deleting') return t('website.status_deleting')`)) {
		t.Fatal("website list does not display the persisted deleting state")
	}
}

func TestWebsiteListHoverStyleIsCompiled(t *testing.T) {
	css, err := os.ReadFile("../static/css/main.css")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(css, []byte(`hover\:bg-gray-700\/40:hover`)) {
		t.Fatal("compiled CSS is missing the website row hover rule")
	}
}

func TestWPFleetOverviewPanelAPIContract(t *testing.T) {
	panel, err := os.ReadFile("../templates/wp_fleet_overview.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range [][]byte{
		[]byte(`api('/wp-fleet/overview', { signal: controller.signal, suppressToast: true })`),
		[]byte(`api('/wp-fleet/inventory-refresh', { method: 'POST' })`),
		[]byte(`api('/websites/' + site.id + '/wp-update-checks'`),
		[]byte(`new TextEncoder().encode(query).length > 128`),
		[]byte(`toLocaleDateString(currentLocale())`),
		[]byte(`toLocaleString(currentLocale())`),
	} {
		if !bytes.Contains(panel, required) {
			t.Fatalf("fleet overview panel is missing API contract %q", required)
		}
	}
	for _, forbidden := range [][]byte{
		[]byte(`setInterval(`),
		[]byte(`/wp-inventory`),
		[]byte(`toLocaleDateString('zh-CN')`),
		[]byte(`toLocaleString('zh-CN')`),
	} {
		if bytes.Contains(panel, forbidden) {
			t.Fatalf("fleet overview panel contains forbidden API behavior %q", forbidden)
		}
	}
}

func TestWPFleetOverviewPanelBehavior(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not available")
	}
	script := wpFleetOverviewPanelScript(t)
	harness := []byte(`
function assert(condition, message) {
    if (!condition) throw new Error(message);
}
global.t = (key, params = {}) => key + (params.count === undefined ? '' : ':' + params.count);
global.currentLocale = () => 'en-US';
global.showToast = () => {};

const inventory = (status, successful, updates, stale = false) => ({
    status,
    has_successful_inventory: successful,
    wordpress_version: successful ? '7.0' : '',
    plugin_updates: updates,
    theme_updates: 0,
    core_upgrade_available: false,
    update_total: updates,
    last_attempt_at: '2026-07-21T00:00:00Z',
    last_success_at: successful ? '2026-07-21T00:00:00Z' : null,
    stale,
});
const site = (id, domain, siteType, status, health, siteInventory, createdAt) => ({
    id,
    name: domain.split('.')[0],
    domain,
    site_type: siteType,
    status,
    created_at: createdAt || '2026-07-21T00:00:00Z',
    expires_at: null,
    ssl_enabled: false,
    ssl_state: 'disabled',
    monitoring_enabled: false,
    backup_enabled: false,
    file_lock_enabled: false,
    fastcgi_cache_enabled: false,
    access_log_mode: 'off',
    update_checks_disabled: false,
    health: { level: health, issues: [] },
    inventory: siteInventory,
});
const sites = [
    site(1, 'alpha.example', 'wordpress', 'active', 'critical', inventory('complete', true, 1), '2026-07-20T00:00:00Z'),
    site(2, 'beta.example', 'wordpress', 'paused', 'warning', inventory('failed', true, 2, true), '2026-07-19T00:00:00Z'),
    site(3, 'gamma.example', 'wordpress', 'creating', 'unknown', inventory('unknown', false, 0), '2026-07-18T00:00:00Z'),
    site(4, 'delta.example', 'php', 'active', 'healthy', null, '2026-07-17T00:00:00Z'),
    site(5, 'epsilon.example', 'wordpress', 'deleting', 'healthy', inventory('complete', true, 0), '2026-07-21T00:00:00Z'),
];
const counts = {
    total_sites: 5,
    wordpress_sites: 4,
    critical_sites: 1,
    warning_sites: 1,
    unknown_sites: 1,
    healthy_sites: 2,
    update_sites: 2,
    failed_inventory_sites: 1,
    stale_inventory_sites: 1,
    inventory_attention_sites: 1,
    uncollected_sites: 1,
};
const data = (nextSites = sites, nextCounts = counts) => ({ generated_at: '2026-07-21T00:00:00Z', counts: nextCounts, sites: nextSites });

(async () => {
    const panel = wpFleetOverview();
    panel.overview = panel.wordpressOnlyOverview(data());

    assert(panel.tileTone(0, 'orange').box === 'border-gray-700 bg-gray-800/70', 'zero count should render neutral tile');
    assert(panel.tileTone(0, 'orange').label === 'text-gray-400', 'zero count should render neutral label');
    assert(panel.tileTone(1, 'orange').box === 'border-orange-900/70 bg-orange-950/20', 'nonzero orange count should render orange tile');
    assert(panel.tileTone(2, 'red').value === 'text-red-200', 'nonzero red count should render red value');
    assert(panel.tileTone(3, 'yellow').label === 'text-yellow-300', 'nonzero yellow count should render yellow label');

    assert(panel.filteredSites().map(item => item.id).join(',') === '1,2,3,5', 'PHP sites automatically excluded');
    assert(panel.overview.counts.total_sites === 4 && panel.overview.counts.healthy_sites === 1, 'WordPress-only counts');
    panel.healthFilter = 'warning';
    panel.updateFilter = 'has_updates';
    panel.search = ' beta ';
    assert(panel.filteredSites().map(item => item.id).join(',') === '2', 'combined filtering');

    panel.healthFilter = 'all';
    panel.updateFilter = 'all';
    panel.search = 'a'.repeat(128);
    panel.filteredSites();
    assert(panel.searchError === '', '128 byte search accepted');
    panel.search = '测'.repeat(43);
    assert(panel.filteredSites().length === 0 && panel.searchError === 'wp_fleet.search_too_long', '129 byte search rejected');

    panel.search = '';
    assert(panel.filteredSites().map(item => item.id).join(',') === '1,2,3,5', 'attention sorting remains fixed');

    assert(['active', 'paused', 'error', 'creating', 'deleting'].map(value => panel.statusKey(value)).join(',') === [
        'wp_fleet.status_active', 'wp_fleet.status_paused', 'wp_fleet.status_error', 'wp_fleet.status_creating', 'wp_fleet.status_deleting'
    ].join(','), 'five website statuses');

    let usedLocale = '';
    const originalDate = Date.prototype.toLocaleDateString;
    Date.prototype.toLocaleDateString = function(locale) { usedLocale = locale; return 'date'; };
    assert(panel.displayDate('2026-07-21T00:00:00Z') === 'date' && usedLocale === 'en-US', 'current locale date');
    Date.prototype.toLocaleDateString = originalDate;

    let resolveFirst;
    let resolveSecond;
    let calls = 0;
    global.api = () => new Promise(resolve => {
        calls++;
        if (calls === 1) resolveFirst = resolve;
        else resolveSecond = resolve;
    });
    const first = panel.loadOverview();
    const second = panel.loadOverview();
    const secondData = data([sites[4]], { ...counts, total_sites: 1, critical_sites: 0, warning_sites: 0, unknown_sites: 0, healthy_sites: 1 });
    resolveSecond({ data: secondData });
    await second;
    resolveFirst({ data: data([sites[0]]) });
    await first;
    assert(panel.overview.sites[0].id === 5, 'old response discarded');
    assert(panel.overview.counts.total_sites === 1, 'counts use API response');

    const previous = panel.overview;
    global.api = async () => { throw new Error('reload failed'); };
    await panel.loadOverview();
    assert(panel.overview === previous && panel.staleOverview && panel.loadError === 'reload failed', 'reload failure preserves old overview');

    const initialFailure = wpFleetOverview();
    global.api = async () => { throw new Error('initial failed'); };
    await initialFailure.loadOverview();
    assert(initialFailure.overview === null && !initialFailure.staleOverview && initialFailure.loadError === 'initial failed', 'initial failure state');

    const empty = wpFleetOverview();
    global.api = async () => ({ data: data([], { ...counts, total_sites: 0, critical_sites: 0, warning_sites: 0, unknown_sites: 0, healthy_sites: 0 }) });
    await empty.loadOverview();
    assert(Array.isArray(empty.overview.sites) && empty.overview.sites.length === 0, 'empty state');

    const bulk = wpFleetOverview();
    bulk.overview = bulk.wordpressOnlyOverview(data());
    global.api = async (path, options = {}) => {
        if (path === '/wp-fleet/inventory-refresh') {
            assert(options.method === 'POST', 'bulk refresh uses POST');
            return { data: { site_ids: [1, 2], created: 1, existing: 1, failed: 0 } };
        }
        if (path === '/wp-fleet/overview') {
            return { data: data([sites[0], sites[1]], { ...counts, total_sites: 2 }) };
        }
        throw new Error('unexpected API path ' + path);
    };
    await bulk.startBulkRefresh();
    assert(!bulk.bulkRefresh.running && bulk.bulkRefresh.finished, 'bulk refresh reaches terminal state');
    assert(bulk.bulkRefresh.total === 2 && bulk.bulkRefresh.succeeded === 1 && bulk.bulkRefresh.failed === 1 && bulk.bulkRefresh.existing === 1, 'bulk refresh progress summary');

    const restricted = site(6, 'restricted.example', 'wordpress', 'active', 'healthy', inventory('complete', true, 3));
    restricted.update_checks_disabled = true;
    panel.overview = panel.wordpressOnlyOverview(data([sites[0], restricted], { ...counts, total_sites: 2 }));
    panel.updateFilter = 'has_updates';
    assert(panel.filteredSites().map(item => item.id).join(',') === '1', 'disabled sites excluded from has-updates filter');
    panel.updateFilter = 'no_updates';
    assert(panel.filteredSites().length === 0, 'disabled sites excluded from no-updates filter');
    assert(panel.overview.counts.update_sites === 1 && panel.disabledUpdateCheckCount() === 1, 'disabled sites excluded from update count');

    global.api = async (path, options = {}) => {
        if (path === '/websites/6/wp-update-checks') {
            assert(options.method === 'PUT' && options.body.enabled === true, 'quick toggle request');
            return { data: { enabled: true } };
        }
        if (path === '/wp-fleet/overview') {
            const refreshed = { ...restricted, update_checks_disabled: false, health: { level: 'warning', issues: ['updates_available'] } };
            return { data: data([refreshed], { ...counts, total_sites: 1 }) };
        }
        throw new Error('unexpected toggle path ' + path);
    };
    await panel.toggleUpdateChecks(restricted);
    assert(panel.overview.sites[0].update_checks_disabled === false && panel.overview.sites[0].health.level === 'warning' && panel.updateCheckSavingSiteID === null, 'quick toggle reloads authoritative row health and clears saving state');

    const failedToggle = panel.overview.sites[0];
    global.api = async () => { throw new Error('toggle failed'); };
    await panel.toggleUpdateChecks(failedToggle);
    assert(failedToggle.update_checks_disabled === false && panel.updateCheckSavingSiteID === null, 'failed toggle preserves row state');

    restricted.update_checks_disabled = true;
    const restrictedBulk = wpFleetOverview();
    restrictedBulk.overview = restrictedBulk.wordpressOnlyOverview(data([restricted], { ...counts, total_sites: 1 }));
    global.api = async (path) => {
        if (path === '/wp-fleet/inventory-refresh') return { data: { site_ids: [6], created: 1, existing: 0, failed: 0 } };
        if (path === '/wp-fleet/overview') return { data: data([restricted], { ...counts, total_sites: 1 }) };
        throw new Error('unexpected restricted API path ' + path);
    };
    await restrictedBulk.startBulkRefresh();
    assert(restrictedBulk.bulkRefresh.restricted === 1 && restrictedBulk.bulkRefresh.succeeded === 0 && restrictedBulk.bulkRefresh.failed === 0, 'restricted completion bucket');

    const retrying = wpFleetOverview();
    retrying.overview = retrying.wordpressOnlyOverview(data([sites[4]], { ...counts, total_sites: 1 }));
    retrying.bulkRefresh = { running: true, finished: false, total: 1, completed: 0, succeeded: 0, restricted: 0, failed: 0, enqueueFailed: 0, existing: 0, siteIDs: [5], error: '' };
    let loadAttempts = 0;
    retrying.loadOverview = async () => {
        loadAttempts++;
        if (loadAttempts === 1) return null;
        if (loadAttempts < 4) return false;
        return true;
    };
    const originalTimeout = global.setTimeout;
    global.setTimeout = callback => { callback(); return 0; };
    await retrying.pollBulkRefresh();
    global.setTimeout = originalTimeout;
    assert(loadAttempts === 5 && retrying.bulkRefresh.finished && !retrying.bulkRefresh.error, 'superseded and transient failures are retried before final reload');

    const many = [];
    for (let index = 0; index < 300; index++) many.push(site(index + 10, 'site-' + index + '.example', 'wordpress', 'active', index % 2 ? 'healthy' : 'warning', inventory('complete', true, index % 3), '2026-07-21T00:00:00Z'));
    panel.overview = data(many, counts);
    panel.updateFilter = 'all';
    panel.search = 'site';
    assert(panel.filteredSites().length === 300, '300 site filtering warmup');
    const started = performance.now();
    for (let iteration = 0; iteration < 5; iteration++) {
        assert(panel.filteredSites().length === 300, '300 site filtering');
    }
    const filterElapsed = (performance.now() - started) / 5;
    assert(filterElapsed < 50, '300 site filtering budget');
    console.log('fleet-filter-300-ms=' + filterElapsed.toFixed(3));
})().catch(error => {
    console.error(error);
    process.exit(1);
});
`)
	testScript := append(append([]byte{}, script...), harness...)
	scriptPath := filepath.Join(t.TempDir(), "wp-fleet-overview-behavior.js")
	if err := os.WriteFile(scriptPath, testScript, 0600); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(node, scriptPath).CombinedOutput()
	if err != nil {
		t.Fatalf("fleet overview behavior failed: %v\n%s", err, output)
	}
	if output = bytes.TrimSpace(output); len(output) > 0 {
		t.Log(string(output))
	}
}

func wpFleetOverviewPanelScript(t *testing.T) []byte {
	t.Helper()
	rendered := renderPage(t, "wordpress_overview.html", "wordpress_overview_content")
	scriptPattern := regexp.MustCompile(`(?s)<script>(.*?)</script>`)
	for _, match := range scriptPattern.FindAllSubmatch(rendered, -1) {
		if bytes.Contains(match[1], []byte(`function wpFleetOverview()`)) {
			return match[1]
		}
	}
	t.Fatal("rendered WordPress overview page is missing the fleet overview script")
	return nil
}

func TestWPInventoryPanelIsIsolatedAndWired(t *testing.T) {
	detail, err := os.ReadFile("../templates/website_detail.html")
	if err != nil {
		t.Fatal(err)
	}
	panel, err := os.ReadFile("../templates/wp_inventory_panel.html")
	if err != nil {
		t.Fatal(err)
	}
	wordpressDetail, err := os.ReadFile("../templates/wordpress_site_detail.html")
	if err != nil {
		t.Fatal(err)
	}
	call := []byte(`{{template "wp_inventory_panel" .}}`)
	if count := bytes.Count(detail, call); count != 0 {
		t.Fatalf("website management inventory template calls = %d, want 0", count)
	}
	if count := bytes.Count(wordpressDetail, call); count != 1 {
		t.Fatalf("WordPress detail inventory template calls = %d, want 1", count)
	}
	for _, forbidden := range [][]byte{
		[]byte(`function wpInventoryPanel()`),
		[]byte(`/wp-inventory`),
		[]byte(`pollTimer`),
	} {
		if bytes.Contains(detail, forbidden) {
			t.Fatalf("website detail contains inventory implementation %q", forbidden)
		}
	}
	for _, required := range [][]byte{
		[]byte(`{{define "wp_inventory_panel"}}`),
		[]byte(`function wpInventoryPanel()`),
		[]byte(`x-effect="setSite(site)"`),
		[]byte(`x-show="site && site.site_type === 'wordpress'"`),
	} {
		if !bytes.Contains(panel, required) {
			t.Fatalf("inventory panel is missing %q", required)
		}
	}
	if bytes.Contains(panel, []byte(`{{template "base" .}}`)) {
		t.Fatal("inventory panel must not render the base template")
	}
	rendered := renderPage(t, "wordpress_site_detail.html", "wordpress_site_detail_content")
	if !bytes.Contains(rendered, []byte(`function wpInventoryPanel()`)) {
		t.Fatal("rendered WordPress detail is missing the inventory component")
	}
	if !bytes.Contains(rendered, []byte(`function wordpressSiteDetail()`)) {
		t.Fatal("rendered WordPress detail is missing its site loader")
	}
}

func TestWPCoreUpdatePanelIsWiredAndUsesFixedAPIContract(t *testing.T) {
	panel, err := os.ReadFile("../templates/wp_core_update_panel.html")
	if err != nil {
		t.Fatal(err)
	}
	detail, err := os.ReadFile("../templates/wordpress_site_detail.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range [][]byte{
		[]byte(`{{template "wp_core_update_panel" .}}`),
		[]byte(`api('/websites/' + siteID + '/wp-core-update/preview'`),
		[]byte(`api('/websites/' + siteID + '/wp-core-update/confirm'`),
		[]byte(`api('/websites/' + siteID + '/wp-core-update/tasks/latest'`),
		[]byte(`'/wp-core-update/tasks/' + encodeURIComponent(taskID)`),
		[]byte(`confirmation_token: preview.confirmation_token`),
		[]byte(`target_version: preview.target_version`),
		[]byte(`database_backup_mode: this.databaseBackupMode`),
		[]byte(`signal: this.preparationController.signal`),
		[]byte(`cancelPreparation()`),
		[]byte(`confirm: true`),
		[]byte(`confirmModal(`),
		[]byte(`timeout: 30 * 60 * 1000`),
	} {
		source := panel
		if bytes.HasPrefix(required, []byte(`{{template`)) {
			source = detail
		}
		if !bytes.Contains(source, required) {
			t.Fatalf("core update UI is missing %q", required)
		}
	}
	for _, forbidden := range [][]byte{
		[]byte(`download_url`),
		[]byte(`package_snapshot_path`),
		[]byte(`downloaded_sha256`),
		[]byte(`sessionStorage`),
		[]byte(`setInterval(`),
	} {
		if bytes.Contains(panel, forbidden) {
			t.Fatalf("core update UI contains forbidden behavior %q", forbidden)
		}
	}
	rendered := renderPage(t, "wordpress_site_detail.html", "wordpress_site_detail_content")
	if !bytes.Contains(rendered, []byte(`function wpCoreUpdatePanel()`)) {
		t.Fatal("rendered WordPress detail is missing the core update component")
	}
}

func TestWPCoreUpdatePanelBehavior(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not available")
	}
	rendered := renderPage(t, "wordpress_site_detail.html", "wordpress_site_detail_content")
	scriptPattern := regexp.MustCompile(`(?s)<script>(.*?)</script>`)
	var script []byte
	for _, match := range scriptPattern.FindAllSubmatch(rendered, -1) {
		if bytes.Contains(match[1], []byte(`function wpCoreUpdatePanel()`)) {
			script = match[1]
			break
		}
	}
	if len(script) == 0 {
		t.Fatal("core update panel script not found")
	}
	harness := []byte(`
function assert(condition, message) { if (!condition) throw new Error(message); }
global.t = (key, params = {}) => key;
global.window = {};
(async () => {
    const panel = wpCoreUpdatePanel();
    panel.siteID = 7;
    assert(panel.validPreview({
        available: true, site_id: 7, current_version: '7.0.1', target_version: '7.0.2',
        confirmation_token: 'opaque', verification_required: 'official_verified',
        database_backup: true, core_files_backup: true, uploads_included: false
    }), 'valid preview rejected');
    assert(!panel.validPreview({ available: true, site_id: 8 }), 'cross-site preview accepted');
    assert(panel.validUpToDate({ available: false, site_id: 7, current_version: '7.0.2' }), 'valid up-to-date response rejected');
    assert(!panel.validUpToDate({ available: false, site_id: 8, current_version: '7.0.2' }), 'cross-site up-to-date response accepted');
    assert(!panel.validUpToDate({ available: true, site_id: 7, current_version: '7.0.2' }), 'available preview accepted as up-to-date');
    assert(!panel.validUpToDate({ available: false, site_id: 7, current_version: '' }), 'empty current_version accepted as up-to-date');

    panel.siteID = 7;
    const originalLoadLatestTask = panel.loadLatestTask;
    const originalLoadPreview = panel.loadPreview;
    let automaticPreviewLoads = 0;
    panel.loadLatestTask = async () => false;
    panel.loadPreview = async () => { automaticPreviewLoads++; };
    await panel.initializeSite(7, panel.generation);
    assert(automaticPreviewLoads === 1, 'page load should automatically prepare the core update preview');
    panel.loadLatestTask = async () => true;
    await panel.initializeSite(7, panel.generation);
    assert(automaticPreviewLoads === 1, 'active task recovery must suppress automatic preview preparation');

    let resolveLatestTask;
    panel.loadLatestTask = () => new Promise(resolve => { resolveLatestTask = resolve; });
    const staleInitialization = panel.initializeSite(7, panel.generation);
    panel.siteID = 8;
    panel.generation++;
    resolveLatestTask(false);
    await staleInitialization;
    assert(automaticPreviewLoads === 1, 'stale site initialization must not prepare a preview');
    panel.siteID = 7;
    panel.loadLatestTask = originalLoadLatestTask.bind(panel);
    panel.loadPreview = originalLoadPreview.bind(panel);

    global.api = async () => ({ data: { available: false, site_id: 7, current_version: '7.0.2' } });
    await panel.loadPreview();
    assert(panel.upToDate && panel.upToDate.current_version === '7.0.2', 'up-to-date response was not recorded');
    assert(panel.preview === null, 'up-to-date response should not populate preview');
    assert(panel.error === '', 'up-to-date response should not surface as an error');

    global.api = async () => ({ data: {
        available: true, site_id: 7, current_version: '7.0.1', target_version: '7.0.2',
        confirmation_token: 'opaque', verification_required: 'official_verified',
        database_backup: true, core_files_backup: true, uploads_included: false
    } });
    await panel.loadPreview();
    assert(panel.upToDate === null, 'up-to-date state was not cleared once an update became available');
    assert(panel.preview && panel.preview.target_version === '7.0.2', 'available preview was not recorded');

    assert(panel.validTask({ task_id: 'wpu_test', site_id: 7, component_type: 'core', task_kind: 'update', status: 'queued' }), 'valid task rejected');
    assert(!panel.validTask({ task_id: 'wpu_test', site_id: 8, component_type: 'core', task_kind: 'update', status: 'queued' }), 'cross-site task accepted');
    panel.task = { status: 'interrupted_unknown', stage: 'health_check' };
    assert(panel.taskStatusText() === 'wp_core_update.status_interrupted_unknown', 'interrupted status mapping');
    assert(panel.stageText() === 'wp_core_update.stage_health_check', 'health-check stage mapping');
    panel.task = { status: 'failed', stage: 'core_upgrader_locked' };
    assert(panel.stageText() === 'wp_core_update.stage_core_upgrader_locked', 'core updater lock stage mapping');

    panel.task = null;
    global.api = async () => ({ data: {
        task_id: 'wpu_finished', site_id: 7, component_type: 'core', task_kind: 'update', status: 'failed', stage: 'rollback',
        current_version: '7.0.1', target_version: '7.0.2', requested_at: new Date().toISOString()
    } });
    const bareLoadOfFinishedTask = await panel.loadLatestTask();
    assert(bareLoadOfFinishedTask === false && panel.task === null,
        'a bare page load must not resurrect a finished task as if it just happened');

    global.api = async () => ({ data: {
        task_id: 'wpu_running', site_id: 7, component_type: 'core', task_kind: 'update', status: 'running', stage: 'updating_core',
        current_version: '7.0.1', target_version: '7.0.2', requested_at: new Date().toISOString()
    } });
    const bareLoadOfActiveTask = await panel.loadLatestTask();
    assert(bareLoadOfActiveTask === true && panel.task && panel.task.task_id === 'wpu_running',
        'a bare page load should still resume watching an in-progress task');
    panel.stopPolling();
    panel.task = null;

    panel.task = { task_id: 'stale', site_id: 7, component_type: 'core', task_kind: 'update', status: 'queued', stage: 'queued' };
    let scheduled = 0;
    panel.schedulePoll = () => { scheduled++; };
    global.api = async () => { const error = new Error('not found'); error.status = 404; throw error; };
    await panel.pollTask();
    assert(panel.task === null, '404 task was not cleared');
    assert(scheduled === 0, '404 task scheduled another poll');

    panel.task = { task_id: 'done', site_id: 7, component_type: 'core', task_kind: 'update', status: 'queued', stage: 'queued' };
    global.api = async () => ({ data: { task_id: 'done', site_id: 7, component_type: 'core', task_kind: 'update', status: 'success', stage: 'complete' } });
    await panel.pollTask();
    assert(panel.task.status === 'success', 'terminal task not retained for display');

    scheduled = 0;
    panel.task = null;
    const recent = new Date().toISOString();
    global.api = async () => ({ data: {
        task_id: 'latest', site_id: 7, component_type: 'core', task_kind: 'update', status: 'running', stage: 'updating_core',
        current_version: '7.0.1', target_version: '7.0.2', requested_at: recent
    } });
    const recovered = await panel.loadLatestTask({ preview: { current_version: '7.0.1', target_version: '7.0.2' }, since: Date.now() });
    assert(recovered === true && panel.task.task_id === 'latest', 'recent matching task was not recovered');
    assert(scheduled === 1, 'active recovered task was not scheduled');

    panel.stopPolling();
    panel.task = null;
    global.api = async () => ({ data: {
        task_id: 'old', site_id: 7, component_type: 'core', task_kind: 'update', status: 'success', stage: 'complete',
        current_version: '7.0.1', target_version: '7.0.2', requested_at: '2020-01-01T00:00:00Z'
    } });
    const stale = await panel.loadLatestTask({ preview: { current_version: '7.0.1', target_version: '7.0.2' }, since: Date.now() });
    assert(stale === false && panel.task === null, 'old matching task was accepted as confirmation recovery');

    global.api = async () => ({ data: {
        task_id: 'previous', site_id: 7, component_type: 'core', task_kind: 'update', status: 'success', stage: 'complete',
        current_version: '7.0.1', target_version: '7.0.2', requested_at: new Date().toISOString()
    } });
    const previous = await panel.loadLatestTask({ preview: { current_version: '7.0.1', target_version: '7.0.2' }, since: Date.now(), previousTaskID: 'previous' });
    assert(previous === false && panel.task === null, 'pre-existing task was accepted as confirmation recovery');

    for (const mismatch of [
        { id: 'wrong-current', current: '7.0.0', target: '7.0.2' },
        { id: 'wrong-target', current: '7.0.1', target: '7.0.3' },
    ]) {
        global.api = async () => ({ data: {
            task_id: mismatch.id, site_id: 7, component_type: 'core', task_kind: 'update', status: 'running', stage: 'updating_core',
            current_version: mismatch.current, target_version: mismatch.target, requested_at: new Date().toISOString()
        } });
        const versionMismatch = await panel.loadLatestTask({ preview: { current_version: '7.0.1', target_version: '7.0.2' }, since: Date.now() });
        assert(versionMismatch === false && panel.task === null, mismatch.id + ' task was accepted as confirmation recovery');
    }
})().catch(error => { console.error(error); process.exit(1); });
`)
	testScript := append(append([]byte{}, script...), harness...)
	scriptPath := filepath.Join(t.TempDir(), "wp-core-update-panel-behavior.js")
	if err := os.WriteFile(scriptPath, testScript, 0600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(node, scriptPath).CombinedOutput(); err != nil {
		t.Fatalf("core update panel behavior failed: %v\n%s", err, output)
	}
}

func TestAPIErrorPreservesHTTPStatus(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not available")
	}
	app, err := os.ReadFile("../static/js/app.js")
	if err != nil {
		t.Fatal(err)
	}
	harness := []byte(`
global.window = { WP_PANEL_I18N: { lang: 'zh-CN', messages: {} }, location: {} };
global.document = {
    body: { dataset: { panelPrefix: '/panel' } },
    querySelector: () => ({ content: 'csrf' }),
};
global.fetch = async () => ({
    status: 404,
    ok: false,
    headers: { get: () => 'application/json' },
    json: async () => ({ success: false, message: 'not found' }),
});
api('/missing', { suppressToast: true }).then(
    () => { throw new Error('request unexpectedly succeeded'); },
    error => {
        if (error.status !== 404) throw new Error('HTTP status was not preserved');
    }
).catch(error => { console.error(error); process.exit(1); });
`)
	testScript := append(append([]byte{}, app...), harness...)
	scriptPath := filepath.Join(t.TempDir(), "api-status.js")
	if err := os.WriteFile(scriptPath, testScript, 0600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(node, scriptPath).CombinedOutput(); err != nil {
		t.Fatalf("API status behavior failed: %v\n%s", err, output)
	}
}

func TestRenderSafeMarkdownSupportsAIOutputWithoutHTMLInjection(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not available")
	}
	app, err := os.ReadFile("../static/js/app.js")
	if err != nil {
		t.Fatal(err)
	}
	harness := []byte(`
const fence = String.fromCharCode(96, 96, 96);
const markdown = '# 标题\n\n| 项目 | 结果 |\n| --- | --- |\n| 状态 | **正常** |\n\n> 证据\n\n' + fence + '\n<unsafe>\n' + fence + '\n[安全链接](https://example.com) [危险链接](javascript:alert(1)) [反斜杠链接](/\\attacker.example/path) <img src=x onerror=alert(1)>';
const rendered = renderSafeMarkdown(markdown);
for (const expected of ['<h1', '<table', '<blockquote', '<pre', 'href="https://example.com"', '&lt;unsafe&gt;']) {
    if (!rendered.includes(expected)) throw new Error('missing Markdown output: ' + expected + '\n' + rendered);
}

for (const forbidden of ['href="javascript:', 'href="/\\attacker', '<img']) {
    if (rendered.includes(forbidden)) throw new Error('unsafe output retained: ' + forbidden + '\n' + rendered);
}
`)
	testScript := append(append([]byte{}, app...), harness...)
	scriptPath := filepath.Join(t.TempDir(), "safe-markdown.js")
	if err := os.WriteFile(scriptPath, testScript, 0600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(node, scriptPath).CombinedOutput(); err != nil {
		t.Fatalf("safe Markdown behavior failed: %v\n%s", err, output)
	}
}

func TestLegacyLogDetailAIEndpointIsRemoved(t *testing.T) {
	source, err := os.ReadFile("router.go")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(source, []byte(`/api/log-analysis/:id/details/ai`)) {
		t.Fatal("legacy log detail AI endpoint is still registered")
	}
}

func TestLogAnalysisUsesManualAIEntryWithPersistentProgress(t *testing.T) {
	template, err := os.ReadFile("../templates/log_analysis.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range [][]byte{
		[]byte(`x-show="detailAILoading"`),
		[]byte(`log_analysis.ai_session_wait_help`),
		[]byte(`detailAILoading ? t('log_analysis.detail_ai_running') : t('log_analysis.continue_diagnosis')`),
	} {
		if !bytes.Contains(template, required) {
			t.Fatalf("log analysis AI progress UI missing %q", required)
		}
	}
	for _, forbidden := range [][]byte{[]byte(`x-model="useAI"`), []byte(`autoOpenAI`), []byte(`use_ai: this.useAI`)} {
		if bytes.Contains(template, forbidden) {
			t.Fatalf("log analysis still contains automatic AI entry %q", forbidden)
		}
	}
}

func TestWPInventoryPanelAPIContract(t *testing.T) {
	panel, err := os.ReadFile("../templates/wp_inventory_panel.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range [][]byte{
		[]byte(`api('/websites/' + siteID + '/wp-inventory'`),
		[]byte(`api('/websites/' + siteID + '/wp-inventory/refresh', { method: 'POST'`),
		[]byte(`'/wp-inventory/tasks/' + encodeURIComponent(taskID)`),
		[]byte(`new URLSearchParams()`),
		[]byte(`params.set('page_size', String(state.pageSize))`),
		[]byte(`currentPage().total > currentPage().pageSize`),
		[]byte(`item.current_version || t('common.none')`),
		[]byte(`!item.network_active && !item.active && !item.current_theme`),
		[]byte(`if (tab === 'plugins') return 'plugin'`),
		[]byte(`if (tab === 'themes') return 'theme'`),
		[]byte(`this.componentUpdateAPI() + '/preview?component_key=' + encodeURIComponent(item.key)`),
		[]byte(`this.componentUpdateAPI() + '/confirm'`),
		[]byte(`this.componentUpdateAPI() + '/tasks/latest?component_key=' + encodeURIComponent(componentKey)`),
		[]byte(`this.componentUpdateAPI() + '/tasks/' + encodeURIComponent(taskID)`),
		[]byte(`confirmation_token: preview.confirmation_token`),
		[]byte(`target_version: preview.target_version`),
		[]byte(`database_backup_mode: this.pluginUpdate.databaseBackupMode`),
		[]byte(`signal: this.pluginUpdate.preparationController.signal`),
		[]byte(`cancelPluginPreparation()`),
		[]byte(`confirm: true`),
		[]byte(`pluginUpdate.preview?.current_theme === true && !pluginUpdate.riskAccepted`),
		[]byte(`timeout: 30 * 60 * 1000`),
		[]byte(`@click="selectTab('backups')"`),
		[]byte(`'/wp-update-backups'`),
		[]byte(`'/wp-update-backups/' + encodeURIComponent(backup.backup_id) + '/restore'`),
		[]byte(`'wp_update_backup.restore_confirm'`),
		[]byte(`'wp_update_backup.restore_batch_confirm'`),
		[]byte(`backup.batch_shared`),
		[]byte(`'wp_plugin_batch.rollback_reuse_confirm'`),
		[]byte(`this.invalidatePages();`),
		[]byte(`await this.loadSummary();`),
		[]byte(`setTimeout(() =>`),
	} {
		if !bytes.Contains(panel, required) {
			t.Fatalf("inventory panel is missing API contract %q", required)
		}
	}
	for _, forbidden := range [][]byte{
		[]byte(`setInterval(`),
		[]byte(`params.set('response'`),
		[]byte(`params.set('sort'`),
		[]byte(`params.set('order'`),
		[]byte(`params.set('column'`),
		[]byte(`params.set('collection_id'`),
		[]byte(`sessionStorage`),
		[]byte(`localStorage`),
		[]byte(`download_url`),
	} {
		if bytes.Contains(panel, forbidden) {
			t.Fatalf("inventory panel contains forbidden API behavior %q", forbidden)
		}
	}
}

func TestWPInventoryPanelBehavior(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not available")
	}
	script := wpInventoryPanelScript(t)
	harness := []byte(`
function assert(condition, message) {
    if (!condition) throw new Error(message);
}
global.t = key => key;
global.fmtTime = value => String(value);
global.clearTimeout = id => { global.clearedTimer = id; };

(async () => {
    const panel = wpInventoryPanel();
    const summary = (status, successful) => ({
        site_id: 1,
        collection_status: status,
        has_successful_inventory: successful,
        wordpress: {},
        counts: {},
        active_task: null,
        last_error: null
    });

    panel.summary = summary('unknown', false);
    assert(panel.statusKey() === 'wp_inventory.status_unknown', 'unknown status');
    panel.summary = summary('complete', true);
    assert(panel.statusKey() === 'wp_inventory.status_complete', 'complete status');
    panel.summary = summary('failed', true);
    assert(panel.statusKey() === 'wp_inventory.status_failed_stale', 'failed stale status');
    panel.summary = summary('failed', false);
    assert(panel.statusKey() === 'wp_inventory.status_failed_empty', 'failed empty status');
    panel.summary.active_task = { id: 'queued', status: 'queued' };
    assert(panel.statusKey() === 'wp_inventory.status_queued', 'queued priority');
    panel.summary.active_task = { id: 'running', status: 'running' };
    assert(panel.statusKey() === 'wp_inventory.status_running', 'running priority');
    assert(panel.pollDelay(0) === 2000, 'initial poll delay');
    assert(panel.pollDelay(29999) === 2000, 'poll delay before 30 seconds');
    assert(panel.pollDelay(30000) === 5000, 'poll delay after 30 seconds');

    panel.pollTimer = 91;
    panel.stopPolling();
    assert(global.clearedTimer === 91 && panel.pollTimer === null, 'timer cleanup');
    assert(panel.errorKey({ code: 'future_error' }) === 'wp_inventory.error_unknown', 'unknown error fallback');
    assert(panel.errorKey({ code: 'memory_limit_exhausted' }) === 'wp_inventory.error_memory_limit', 'memory limit error key');
    assert(panel.errorKey({ code: 'runner_policy_mismatch' }) === 'wp_inventory.error_policy_mismatch', 'policy mismatch error key');
    assert(panel.errorKey({ code: 'wordpress_bootstrap_failed' }) === 'wp_inventory.error_bootstrap', 'bootstrap error key');
    assert(panel.errorKey({ code: 'wordpress_terminated' }) === 'wp_inventory.error_terminated', 'terminated error key');
    assert(panel.errorKey({ code: 'inventory_limit_exceeded' }) === 'wp_inventory.error_inventory_limit', 'inventory limit error key');
    assert(panel.errorKey({ code: 'runner_start_failed' }) === 'wp_inventory.error_start_failed', 'start failed error key');
    assert(panel.retryHintKey({ code: 'memory_limit_exhausted' }) === 'wp_inventory.retry_useless', 'hard limit retry is useless');
    assert(panel.retryHintKey({ code: 'runner_timeout' }) === 'wp_inventory.retry_hint', 'transient error retry hint');
    panel.summary = { core_upgrade_available: false, counts: { plugin_updates: 0, theme_updates: 0 }, update_checks: { core: false, plugins: false, themes: false } };
    assert(panel.updatesOverallState() === 'unknown', 'no transients means unknown update status');
    panel.summary = { core_upgrade_available: false, counts: { plugin_updates: 0, theme_updates: 0 }, update_checks: { core: true, plugins: true, themes: true } };
    assert(panel.updatesOverallState() === 'up_to_date', 'all transients present with no updates means up to date');
    panel.summary = { core_upgrade_available: true, counts: { plugin_updates: 0, theme_updates: 0 }, update_checks: { core: true, plugins: true, themes: true } };
    assert(panel.updatesOverallState() === 'available', 'core upgrade available overrides');

    panel.siteID = 1;
    panel.requestGeneration = 7;
    panel.loadSummary = async () => {};
    await panel.setSite({ id: 2, site_type: 'wordpress' });
    assert(panel.siteID === 2, 'site switch');
    assert(panel.requestGeneration === 8, 'site switch invalidates old requests');

    panel.summary = summary('complete', true);
    panel.summary.site_id = 2;
    panel.summary.active_task = { id: 'task-id', site_id: 2, status: 'running' };
    panel.pages.plugins.page = 3;
    panel.pages.themes.page = 4;
    panel.pages.updates.page = 5;
    global.api = async () => ({ data: { id: 'task-id', site_id: 2, status: 'succeeded' } });
    await panel.pollTask('task-id');
    assert(panel.pages.plugins.page === 1, 'terminal task resets plugin page');
    assert(panel.pages.themes.page === 1, 'terminal task resets theme page');
    assert(panel.pages.updates.page === 1, 'terminal task resets update page');

    const candidate = { type: 'plugin', key: 'classic-editor/classic-editor.php', current_version: '1.6', target_version: '1.7' };
    assert(panel.canUpdatePlugin(candidate), 'official directory plugin candidate rejected');
    assert(!panel.canUpdatePlugin({ ...candidate, type: 'theme' }), 'theme candidate accepted by plugin updater');
    assert(!panel.canUpdatePlugin({ ...candidate, key: 'hello.php' }), 'unsupported single-file plugin accepted');

    panel.pluginUpdate.componentKey = candidate.key;
    panel.pluginUpdate.componentType = 'plugin';
    assert(panel.validPluginPreview({
        available: true, site_id: 2, component_key: candidate.key, current_version: '1.6', target_version: '1.7',
        confirmation_token: 'opaque', package_source: 'wordpress.org', verification_required: 'structure_only',
        database_backup: true, plugin_files_backup: true
    }), 'valid plugin preview rejected');
    assert(!panel.validPluginPreview({
        available: true, site_id: 1, component_key: candidate.key, current_version: '1.6', target_version: '1.7',
        confirmation_token: 'opaque', package_source: 'wordpress.org', verification_required: 'structure_only',
        database_backup: true, plugin_files_backup: true
    }), 'cross-site plugin preview accepted');
    const themeCandidate = { type: 'theme', key: 'twentytwentyfive', current_version: '1.4', target_version: '1.5' };
    assert(panel.canUpdateComponent(themeCandidate), 'official theme candidate rejected');
    panel.pluginUpdate.componentType = 'theme';
    panel.pluginUpdate.componentKey = themeCandidate.key;
    assert(panel.validPluginPreview({
        available: true, site_id: 2, component_key: themeCandidate.key, current_version: '1.4', target_version: '1.5',
        confirmation_token: 'opaque-theme', risk_token: 'risk', package_source: 'wordpress.org',
        verification_required: 'structure_only', database_backup: true, theme_files_backup: true,
        current_theme: true, template: ''
    }), 'valid current-theme preview rejected');
    panel.pluginUpdate.preview = {
        available: true, site_id: 2, component_key: themeCandidate.key, current_version: '1.4', target_version: '1.5',
        confirmation_token: 'opaque-theme', risk_token: 'risk', package_source: 'wordpress.org',
        verification_required: 'structure_only', database_backup: true, theme_files_backup: true,
        current_theme: true, template: ''
    };
    let themeConfirmCalls = 0;
    global.api = async () => { themeConfirmCalls++; throw new Error('confirm should be gated'); };
    await panel.confirmPluginUpdate();
    assert(themeConfirmCalls === 0, 'current theme update was submitted without explicit risk confirmation');
    panel.pluginUpdate.preview = null;
    panel.pluginUpdate.componentType = 'plugin';
    panel.pluginUpdate.componentKey = candidate.key;

    panel.pluginUpdate.task = {
        task_id: 'plugin-stale', site_id: 2, component_type: 'plugin', component_key: candidate.key,
        task_kind: 'update', status: 'queued', stage: 'queued'
    };
    let pluginScheduled = 0;
    panel.schedulePluginPoll = () => { pluginScheduled++; };
    global.api = async () => { const error = new Error('not found'); error.status = 404; throw error; };
    await panel.pollPluginTask();
    assert(panel.pluginUpdate.task === null, '404 plugin task was not cleared');
    assert(pluginScheduled === 0, '404 plugin task scheduled another poll');

    panel.pluginUpdate.task = {
        task_id: 'plugin-done', site_id: 2, component_type: 'plugin', component_key: candidate.key,
        task_kind: 'update', status: 'queued', stage: 'queued'
    };
    global.api = async () => ({ data: {
        task_id: 'plugin-done', site_id: 2, component_type: 'plugin', component_key: candidate.key,
        task_kind: 'update', status: 'success', stage: 'complete'
    } });
    await panel.pollPluginTask();
    assert(panel.pluginUpdate.task.status === 'success', 'terminal plugin task not retained');

    panel.pluginUpdate.task = null;
    global.api = async () => ({ data: {
        task_id: 'plugin-latest', site_id: 2, component_type: 'plugin', component_key: candidate.key,
        task_kind: 'update', status: 'running', stage: 'updating_component',
        current_version: '1.6', target_version: '1.7', requested_at: new Date().toISOString()
    } });
    const recovered = await panel.loadLatestPluginTask(candidate.key, {
        componentKey: candidate.key, currentVersion: '1.6', targetVersion: '1.7', since: Date.now(), previousTaskID: ''
    });
    assert(recovered === true && panel.pluginUpdate.task.task_id === 'plugin-latest', 'recent plugin task was not recovered');
    assert(pluginScheduled === 1, 'active recovered plugin task was not scheduled');
})().catch(error => {
    console.error(error);
    process.exit(1);
});
`)
	testScript := append(append([]byte{}, script...), harness...)
	scriptPath := filepath.Join(t.TempDir(), "wp-inventory-panel-behavior.js")
	if err := os.WriteFile(scriptPath, testScript, 0600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(node, scriptPath).CombinedOutput(); err != nil {
		t.Fatalf("inventory panel behavior failed: %v\n%s", err, output)
	}
}

func TestWPUSNoUntranslatedPlaceholders(t *testing.T) {
	content, err := os.ReadFile("../i18n/locales/en-US.json")
	if err != nil {
		t.Fatal(err)
	}
	var locale map[string]any
	if err := json.Unmarshal(content, &locale); err != nil {
		t.Fatal(err)
	}
	var walk func(prefix string, node any)
	walk = func(prefix string, node any) {
		switch v := node.(type) {
		case map[string]any:
			for key, child := range v {
				walk(prefix+"."+key, child)
			}
		case string:
			if strings.HasPrefix(v, "EN_TODO:") {
				t.Errorf("%s = %q is an untranslated placeholder", strings.TrimPrefix(prefix, "."), v)
			}
		}
	}
	walk("", locale)
}

func wpInventoryPanelScript(t *testing.T) []byte {
	t.Helper()
	rendered := renderPage(t, "wordpress_site_detail.html", "wordpress_site_detail_content")
	scriptPattern := regexp.MustCompile(`(?s)<script>(.*?)</script>`)
	for _, match := range scriptPattern.FindAllSubmatch(rendered, -1) {
		if bytes.Contains(match[1], []byte(`function wpInventoryPanel()`)) {
			return match[1]
		}
	}
	t.Fatal("rendered WordPress detail is missing the inventory panel script")
	return nil
}

func TestDatabaseManagementRoutesRegistered(t *testing.T) {
	source, err := os.ReadFile("router.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{
		`protected.GET("/api/databases", databaseManagerHandler.List)`,
		`protected.GET("/databases", func(c *gin.Context)`,
		`protected.GET("/databases/:id", func(c *gin.Context)`,
	} {
		if !bytes.Contains(source, []byte(route)) {
			t.Fatalf("router.go missing route %s", route)
		}
	}
}

func TestWebsiteDetailCardOrderAndDatabaseNavigation(t *testing.T) {
	source, err := os.ReadFile("../templates/website_detail.html")
	if err != nil {
		t.Fatal(err)
	}
	monitoring := bytes.Index(source, []byte(`website.site_monitoring`))
	ssl := bytes.Index(source, []byte(`website.ssl_management`))
	nginx := bytes.Index(source, []byte(`website.nginx_custom_config`))
	if monitoring < 0 || ssl < 0 || nginx < 0 || !(monitoring < ssl && ssl < nginx) {
		t.Fatalf("runtime configuration order = monitoring:%d ssl:%d nginx:%d", monitoring, ssl, nginx)
	}
	if !bytes.Contains(source, []byte(`'/databases/' + site.id`)) {
		t.Fatal("website detail is missing the direct database management link")
	}
	if !bytes.Contains(source, []byte(`site.site_type === 'wordpress' ? '' : 'md:col-span-2'`)) {
		t.Fatal("non-WordPress optimization card does not span the full desktop row")
	}
}

func TestManagedMailSettingsUseCompactModalEntries(t *testing.T) {
	alertPage := renderPage(t, "alert.html", "alert_content")
	if !bytes.Contains(alertPage, []byte(`@click="openManagedMailSettings()"`)) || !bytes.Contains(alertPage, []byte(`aria-labelledby="managed-mail-limits-title"`)) {
		t.Fatal("alert SMTP settings are missing the managed-mail modal entry")
	}
	websitePage := renderPage(t, "website_detail.html", "websites_detail_content")
	if !bytes.Contains(websitePage, []byte(`aria-labelledby="site-managed-mail-title"`)) || !bytes.Contains(websitePage, []byte(`managedMailOpen: false`)) {
		t.Fatal("website detail is missing the managed-mail modal")
	}
}

func TestManagedMailPluginReconcilesConflictBeforeLocalEnablement(t *testing.T) {
	source, err := os.ReadFile("../wp-panel-optimizer/includes/trait-managed-mail.php")
	if err != nil {
		t.Fatal(err)
	}
	conflict := bytes.Index(source, []byte(`self::managed_mail_report_conflict($conflict);`))
	localGate := bytes.Index(source, []byte(`if (!$enabled) return;`))
	if conflict < 0 || localGate < 0 || conflict > localGate {
		t.Fatal("managed-mail conflict reconciliation must run before the local enabled gate")
	}
	if !bytes.Contains(source, []byte(`self::managed_mail_report_conflict('', true)`)) {
		t.Fatal("managed-mail confirmation does not clear a stale panel conflict first")
	}
	for _, code := range []string{"panel_authorization_required", "smtp_plugin_conflict", "managed_mail_unavailable", "request_failed"} {
		if !bytes.Contains(source, []byte(`'`+code+`'`)) {
			t.Fatalf("managed-mail settings page does not map confirm error %q", code)
		}
	}
}

func TestManagedMailPluginUsesOptimizerNavigationAndStyles(t *testing.T) {
	settings, err := os.ReadFile("../wp-panel-optimizer/includes/trait-settings.php")
	if err != nil {
		t.Fatal(err)
	}
	managedMail, err := os.ReadFile("../wp-panel-optimizer/includes/trait-managed-mail.php")
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{
		`settings_page_wp-panel-managed-mail`,
		`options-general.php?page=wp-panel-managed-mail`,
		`assets/managed-mail.js`,
		`#wpp-tabs .nav-tab[data-tab]`,
		`method_exists(__CLASS__, 'managed_mail_page')`,
		`self::managed_mail_should_show()`,
	} {
		if !bytes.Contains(settings, []byte(marker)) {
			t.Fatalf("Optimizer settings integration is missing %q", marker)
		}
	}
	if !bytes.Contains(managedMail, []byte(`if (!self::managed_mail_should_show()) return;`)) {
		t.Fatal("managed-mail sidebar menu is not gated by panel authorization")
	}
	if !bytes.Contains(managedMail, []byte(`static $loaded = false;`)) {
		t.Fatal("managed-mail status is not cached within the admin request")
	}
	for _, marker := range []string{
		`/api/sites/managed-mail/settings`,
		`admin_post_wpp_managed_mail_test`,
		`wp_mail(`,
		`name="from_name"`,
		`name="reply_to"`,
		`name="recipient"`,
		`instanceof WPP_Managed_Mailer`,
		`['wp_mail', 'pre_wp_mail', 'phpmailer_init']`,
		`new WP_Hook()`,
		`['disabled' => 'disabled']`,
	} {
		if !bytes.Contains(managedMail, []byte(marker)) {
			t.Fatalf("managed-mail sender settings or test-mail UI is missing %q", marker)
		}
	}
	for _, marker := range []string{
		`wrap wpp-settings wpp-managed-mail`,
		`wpp-masthead`,
		`wpp-tabs`,
		`wpp-section`,
		`wpp-log wpp-mail-log`,
		`wpp-mail-preview-dialog`,
		`data-wpp-mail-preview-close`,
		`data-wpp-mail-preview-id`,
		`wpp-mail-details`,
		`'from_name,reply_to'`,
		`recipients,body,headers,attachments`,
		`wpp_optimizer_managed_mail_db_version') !== '2'`,
		`if ($hasFromName && $hasReplyTo) update_option('wpp_optimizer_managed_mail_db_version', '2')`,
		`$log['from_name'] = $payload['from_name']`,
		`$log['reply_to'] = wp_json_encode($payload['reply_to'])`,
		`!empty($status['lock_from_name'])`,
		`get_option('wpp_optimizer_managed_mail_db_version') === '2'`,
		`NULL AS from_name,NULL AS reply_to`,
		`sandbox="" referrerpolicy="no-referrer"`,
		`check_admin_referer('wpp_managed_mail_view_' . $id)`,
		`['viewed_at' => current_time('mysql', true), 'viewed_by' => get_current_user_id()]`,
	} {
		if !bytes.Contains(managedMail, []byte(marker)) {
			t.Fatalf("managed-mail page is missing shared design marker %q", marker)
		}
	}
	settingsMail := bytes.Index(settings, []byte(`options-general.php?page=wp-panel-managed-mail`))
	settingsAbout := bytes.Index(settings, []byte(`data-tab="about"`))
	mailPageMail := bytes.Index(managedMail, []byte(`options-general.php?page=wp-panel-managed-mail`))
	mailPageAbout := bytes.Index(managedMail, []byte(`wpp_tab=about`))
	if settingsMail < 0 || settingsAbout < 0 || settingsMail > settingsAbout || mailPageMail < 0 || mailPageAbout < 0 || mailPageMail > mailPageAbout {
		t.Fatal("Managed Email must appear before About & Panel Sync in both navigation bars")
	}
}

func TestManagedMailChineseCatalogContainsConfirmationErrors(t *testing.T) {
	catalog, err := os.ReadFile("../wp-panel-optimizer/languages/wp-panel-optimizer-zh_CN.mo")
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{
		"Another SMTP plugin is still active. Remove it before enabling managed email.",
		"Could not refresh the SMTP plugin conflict status. Please try again.",
		"WP Panel SMTP is not ready. Ask the server administrator to check the SMTP settings.",
		"Could not confirm managed email with WP Panel. Please try again.",
		"无法向 WP Panel 确认托管发信，请重试。",
	} {
		if !bytes.Contains(catalog, []byte(text)) {
			t.Fatalf("managed-mail runtime translation catalog is missing %q", text)
		}
	}
}

func TestSidebarNavigationOrder(t *testing.T) {
	source, err := os.ReadFile("../templates/base.html")
	if err != nil {
		t.Fatal(err)
	}
	items := [][]byte{
		[]byte(`href="/{{$.RandomSuffix}}/"`),
		[]byte(`href="/{{$.RandomSuffix}}/websites"`),
		[]byte(`href="/{{$.RandomSuffix}}/files"`),
		[]byte(`href="/{{$.RandomSuffix}}/databases"`),
		[]byte(`href="/{{$.RandomSuffix}}/backups"`),
		[]byte(`href="/{{$.RandomSuffix}}/cron"`),
		[]byte(`href="/{{$.RandomSuffix}}/firewall"`),
		[]byte(`href="/{{$.RandomSuffix}}/security"`),
		[]byte(`href="/{{$.RandomSuffix}}/software"`),
		[]byte(`href="/{{$.RandomSuffix}}/alert"`),
		[]byte(`href="/{{$.RandomSuffix}}/ai-diagnostics"`),
		[]byte(`href="/{{$.RandomSuffix}}/extensions"`),
		[]byte(`href="/{{$.RandomSuffix}}/settings"`),
		[]byte(`href="/{{$.RandomSuffix}}/help"`),
	}
	previous := -1
	for _, item := range items {
		position := bytes.Index(source, item)
		if position < 0 || position <= previous {
			t.Fatalf("sidebar item %s is missing or out of order", item)
		}
		previous = position
	}
}

func TestDatabaseDetailShowsFiveRecentBackupsByDefault(t *testing.T) {
	source, err := os.ReadFile("../templates/database_detail.html")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(source, []byte(`this.backups.slice(0, 5)`)) {
		t.Fatal("database detail does not limit the default backup list to five entries")
	}
}

func TestDatabaseRestoreShowsLongRunningStatusAndBlocksConflictingActions(t *testing.T) {
	source, err := os.ReadFile("../templates/database_detail.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range [][]byte{
		[]byte(`restoreStatusLabel()`),
		[]byte(`restoreElapsedSeconds`),
		[]byte(`website.restore_long_running_help`),
		[]byte(`website.restore_success_elapsed`),
		[]byte(`backupSubmitting || restoreBusy()`),
		[]byte(`dbSubmitting || restoreBusy()`),
		[]byte(`if (data?.status === 'running' || data?.status === 'waiting')`),
		[]byte(`this.sqlProgress = data.sql_progress || null`),
		[]byte(`this.resumeRestoreTask()`),
		[]byte(`{{template "sql_restore_progress" .}}`),
	} {
		if !bytes.Contains(source, expected) {
			t.Fatalf("database restore progress UI is missing %s", expected)
		}
	}
}

func TestDatabaseDetailProvidesWordPressAdministratorEditor(t *testing.T) {
	templateSource, err := os.ReadFile("../templates/database_detail.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range [][]byte{
		[]byte(`@click="openAdminModal()"`),
		[]byte(`'/wp-administrators'`),
		[]byte(`sync_nicename:`),
		[]byte(`sync_admin_email:`),
		[]byte(`destroy_sessions:`),
		[]byte(`crypto.getRandomValues(values)`),
	} {
		if !bytes.Contains(templateSource, expected) {
			t.Fatalf("database detail administrator editor is missing %s", expected)
		}
	}
	routerSource, err := os.ReadFile("router.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range [][]byte{
		[]byte(`protected.GET("/api/websites/:id/wp-administrators", websiteHandler.ListWPAdministrators)`),
		[]byte(`protected.PUT("/api/websites/:id/wp-administrators", websiteHandler.UpdateWPAdministrator)`),
	} {
		if !bytes.Contains(routerSource, expected) {
			t.Fatalf("administrator route is missing %s", expected)
		}
	}
}

func TestFileManagerStartsWithDirectoryList(t *testing.T) {
	source, err := os.ReadFile("../templates/files.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range [][]byte{
		[]byte(`x-model.trim="siteSearch"`),
		[]byte(`@click="openRoot(site.id)"`),
		[]byte(`@click="openRoot(0)"`),
		[]byte(`@click="showRootList()"`),
		[]byte(`url.searchParams.set('site_id', this.selectedSite)`),
		[]byte(`calculateDirectorySize(siteID, path)`),
		[]byte(`'/files/size?site_id='`),
		[]byte(`{ timeout: 65000, suppressToast: true }`),
		[]byte(`deepLinkFailed: false`),
		[]byte(`this.deepLinkFailed = true`),
	} {
		if !bytes.Contains(source, expected) {
			t.Fatalf("file manager is missing directory-list behavior %s", expected)
		}
	}
	if bytes.Contains(source, []byte(`x-model="selectedSite"`)) {
		t.Fatal("file manager still requires the website dropdown")
	}
	if bytes.Contains(source, []byte(`:disabled="directorySizeState`)) {
		t.Fatal("directory size buttons must remain recoverable while a request is in progress")
	}
	if bytes.Contains(source, []byte(`x-show="!siteSearch"`)) {
		t.Fatal("file manager hides the backup directory while filtering websites")
	}
}

func TestDirectorySizeRouteRegistered(t *testing.T) {
	source, err := os.ReadFile("router.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(source, []byte(`protected.GET("/api/files/size", fileHandler.DirectorySize)`)) {
		t.Fatal("directory size route is not registered")
	}
}

func TestFileSearchRouteAndInterfaceAreRegistered(t *testing.T) {
	routerSource, err := os.ReadFile("router.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(routerSource, []byte(`protected.GET("/api/files/search", fileHandler.Search)`)) {
		t.Fatal("file search route is not registered")
	}
	templateSource, err := os.ReadFile("../templates/files.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range [][]byte{
		[]byte(`x-model.trim="search.query"`),
		[]byte(`x-model="search.scope"`),
		[]byte(`'/files/search?site_id='`),
		[]byte(`@click="goPage(1)"`),
		[]byte(`@click="goPage(totalPages)"`),
		[]byte(`downloadPath(f.path)`),
	} {
		if !bytes.Contains(templateSource, expected) {
			t.Fatalf("file search interface is missing %s", expected)
		}
	}
}

func TestPageTitleKeysExist(t *testing.T) {
	for active, key := range pageTitleKeys {
		t.Run(active, func(t *testing.T) {
			if got := i18n.T(i18n.DefaultLang, key); got == key {
				t.Fatalf("missing zh-CN page title key %q", key)
			}
			if got := i18n.T(i18n.English, key); got == key {
				t.Fatalf("missing en-US page title key %q", key)
			}
		})
	}
}

func renderPage(t *testing.T, page, content string) []byte {
	t.Helper()
	data := testPageData(content)
	if page == "website_proxy.html" {
		data["ProxyCapabilities"] = executor.ProxyCapabilitySummary()
	}
	var output bytes.Buffer
	if err := parseTemplates(t).ExecuteTemplate(&output, page, data); err != nil {
		t.Fatalf("render %s: %v", page, err)
	}
	return output.Bytes()
}

func testPageData(content string) map[string]any {
	return map[string]any{
		"Title":           "Test",
		"PanelTitle":      "WP Panel",
		"PanelVersion":    "test",
		"AssetVersion":    "test",
		"ContentTemplate": content,
		"RandomSuffix":    "test",
		"Active":          "dashboard",
		"AssetPrefix":     "/test/assets",
		"CSRFToken":       "test",
		"Lang":            i18n.DefaultLang,
		"MessagesJSON":    i18n.MessagesJSON(i18n.DefaultLang, i18nKeys),
	}
}

func parseTemplates(t *testing.T) *template.Template {
	t.Helper()
	return template.Must(template.New("").Funcs(i18n.FuncMap()).ParseFS(os.DirFS(".."), "templates/*.html"))
}

func TestDNSGuidePages(t *testing.T) {
	for _, page := range []string{"website_new.html", "website_detail.html", "website_proxy.html"} {
		html := string(renderPage(t, page, pageTemplates[page]))
		for _, part := range []string{`x-data="dnsGuide()"`, "/test/assets/js/dns_guide.js", "/test/assets/css/dns_guide.css"} {
			if strings.Count(html, part) != 1 {
				t.Errorf("%s: expected one %s", page, part)
			}
		}
		// Mixing the raw domain with state written by x-effect can leave
		// Alpine's visibility guard stale after a typo is corrected.
		if page != "website_detail.html" && !strings.Contains(html, `x-show="pending || records.length || problem === 'failed'"`) {
			t.Error("DNS reference visibility must follow preview state")
		}
		start := strings.Index(html, `class="dns-table"`)
		if start < 0 {
			t.Fatalf("%s: DNS table missing", page)
		}
		table, _, ok := strings.Cut(html[start:], "</table>")
		if !ok || strings.Count(table, `<th scope="col">`) != 5 || strings.Count(table, "<td>") != 5 ||
			strings.Count(table, "默认") != 2 || strings.Contains(table, "<details") {
			t.Errorf("%s: expected a five-column DNS record with default routing and TTL", page)
		}
		if strings.Contains(html, "添加附加域名") != (page != "website_detail.html") {
			t.Errorf("%s: alias suggestion scope", page)
		}
	}
}

func TestDNSGuideUsesPanelIPv4Only(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not available")
	}
	source, err := os.ReadFile("../static/js/dns_guide.js")
	if err != nil {
		t.Fatal(err)
	}
	script := string(source) + `
const assert = require('node:assert/strict');
const t = key => key;
const window = {location: null};
const api = async (_, {body}) => ({data: {
    records: [], suggestion: '', target: body.target,
    candidates: ['8.8.8.8']
}});
(async () => {
    for (const [url, ip, privateIP] of [
        ['https://192.168.42.123:8443/panel', '192.168.42.123', true],
        ['https://1.1.1.1:8443/', '1.1.1.1', false],
        ['https://panel.example.com/', '', false],
        ['https://[2001:db8::1]/', '', false]
    ]) {
        window.location = new URL(url);
        const guide = dnsGuide();
        await guide.load('example.com', [], false, 0);
        assert.equal(guide.address, ip);
        assert.equal(guide.privateIP, privateIP);
        guide.manual = true;
        for (const edit of ['9.9.9.9', '']) {
            guide.address = edit;
            await guide.load('example.org', [], false, 0);
            assert.equal(guide.target, edit);
            assert.equal(guide.address, edit);
        }
    }
})().catch(error => {console.error(error);process.exitCode = 1});
`
	if out, err := exec.Command(node, "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("DNS guide IPv4 selection: %v\n%s", err, out)
	}
}

func TestWordPressInstallForms(t *testing.T) {
	for _, page := range []string{"website_new.html", "websites.html"} {
		data := testPageData(pageTemplates[page])
		data["WPAdminEmail"] = "owner+wp@example.test"
		data["WPInstallLanguages"] = executor.WPInstallLanguages
		var out bytes.Buffer
		if err := parseTemplates(t).ExecuteTemplate(&out, page, data); err != nil {
			t.Fatal(err)
		}
		for _, binding := range []string{
			`:type="wpVisible ? 'text' : 'password'"`,
			`@click="wpVisible = !wpVisible"`,
			`:type="wpSaved.visible ? 'text' : 'password'"`,
			`@click="wpSaved.visible = !wpSaved.visible"`,
		} {
			if strings.Count(out.String(), binding) != 1 {
				t.Errorf("%s: expected one independent password binding %s", page, binding)
			}
		}
		if strings.Contains(out.String(), "data-reinstall-hint") != (page == "websites.html") {
			t.Errorf("%s: refresh hint should only appear after reinstall", page)
		}
		if page == "website_new.html" && !strings.Contains(out.String(), `body: { domain: body.domain, aliases: body.aliases }`) {
			t.Error("SSL preflight must only send domain and aliases")
		}
		for _, part := range []string{`x-model="wp.language"`, `language: 'en_US'`, `<option value="en_US">English (United States)</option>`, `<option value="zh_CN">简体中文</option>`, `<option value="ja">日本語</option>`, `wpSaved.languageFallback`, `x-model="wp.username"`, `x-model="wp.password"`, `x-model.trim="wp.email"`, `x-model="wp.title"`, `x-model="wp.discourage_indexing"`, `crypto.getRandomValues`, `owner+wp@example.test`, `body.wp_install = {...this.wp}`, `this.showWPLogin(body.wp_install`, `@close="wpSaved = null`} {
			if !strings.Contains(out.String(), part) {
				t.Errorf("%s missing %s", page, part)
			}
		}
	}
}

func TestProxyDiscoveryForm(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not available")
	}
	html := string(renderPage(t, "website_proxy.html", pageTemplates["website_proxy.html"]))
	_, body, ok := strings.Cut(html, "function proxyEditor()")
	if !ok {
		t.Fatal("proxy form missing")
	}
	body, _, _ = strings.Cut(body, "</script>")
	_, viewer, ok := strings.Cut(html, "function siteLogViewer(base)")
	if !ok {
		t.Fatal("site log viewer missing")
	}
	viewer, _, _ = strings.Cut(viewer, "</script>")
	script := "function siteLogViewer(base)" + viewer + "\nfunction proxyEditor()" + body + `
const assert=require('node:assert/strict');
const document={body:{dataset:{panelPrefix:'/panel'}},querySelector:()=>null}, location={pathname:'/panel/websites/new/proxy'};
const notices=[];
function showToast(text,type,options){
    const notice={text,type,options,removed:false};
    notices.push(notice);
    return {remove(){notice.removed=true}};
}
const editor=proxyEditor();
editor.$refs={targets:{},options:{}};
editor.form.domain='music.example.com';
editor.aliases='alt.example.com';
editor.cdnLoaded=editor.cdnEnabled=true;
editor.cdnIDs=[2];
const config={application:{name:'music'},https:true,requirements:{https:true,root_path:true},routes:[{id:'root',path:'/',upstream:{url:'http://127.0.0.1:18863'}}],proxy:{websocket:true,max_request_body_mib:0,request_buffering:false,response_buffering:false},health:{path:'/api/health',expected_status:200,expect:{type:'json',value:true}}};
const r={id:'r1',preview:{config}};
editor.registrations=[r];
editor.choose(r);
assert.equal(editor.selectedID,'r1');
assert.equal(editor.domain,'music.example.com');
assert.equal(editor.sslEnabled,true);
assert.equal(editor.preview,null);
assert.deepEqual(editor.draft().config,{...config,log_mode:'basic',error_log:true,log_retention_days:7,cdn_realip_group_ids:[2]});
editor.form.config.log_mode='off';editor.form.config.log_retention_days=12;
editor.form.config.routes[0].upstream.url='http://127.0.0.1:18000';
assert.equal(editor.matchesSelection(),false);
assert.equal(config.routes[0].upstream.url,'http://127.0.0.1:18863');
editor.manual();
assert.equal(editor.selectedID,'');
assert.equal(editor.draft().config.health,undefined);
assert.equal(editor.form.config.routes[0].upstream.url,'');
assert.deepEqual(editor.draft().aliases,['alt.example.com']);
editor.preview={config}; editor.adopt();
assert.equal(editor.selectedID,'');
assert.equal(editor.draft().config.health.path,'/api/health');
assert.equal(editor.draft().config.log_mode,'off');assert.equal(editor.draft().config.log_retention_days,12);
const t=k=>k;
const app={working_directory:'/srv/app',program:'/usr/bin/bash',arguments:['./manage.sh'],actions:{status:['status','--json'],stop:['stop']},status_format:'json-v1'};
editor.site={config,revision:1};
r.preview.proposal=app;
assert.equal(editor.proposals().length,1);
editor.setupControl(r);
assert.deepEqual(editor.allowed,['status','stop']);
assert.equal(editor.jsonStatus,true);
editor.control={approval:'saved',last:{action:'status',result:'stopped',at:'2026-12-17T00:00:00Z'}};
assert.match(editor.jobText(),/control_stopped/);
assert.match(editor.lastStatus(),/control_stopped/);
editor.control.last.action='start';
assert.equal(editor.lastStatus(),'proxy.unchecked');
editor.control.last.action='status';
editor.lost=true;
assert.equal(editor.lastStatus(),'proxy.unchecked');
editor.lost=false;
editor.site.aliases=[];
editor.site.domain='music.example.com';
editor.fill(editor.site);
editor.panel='settings';
editor.form.config.routes[0].upstream.url='http://127.0.0.1:19999';
editor.cancelEdit();
assert.equal(editor.panel,'');
assert.equal(editor.form.config.routes[0].upstream.url,'http://127.0.0.1:18863');
assert.equal(editor.healthSummary(),'proxy.unchecked');
editor.checks={routes:[{route_id:'root',code:'HEALTH_OK'}]};
assert.equal(editor.healthSummary(),'proxy.healthy');
editor.panel='switch';
assert.equal(editor.healthSummary(),'proxy.unchecked');
editor.cancelEdit();
editor.site.config={...config,application:{id:'a',instance_id:'one'}};
assert.equal(editor.changedTargets().length,0);
r.preview.config={...editor.site.config,routes:[{path:'/',upstream:{url:'http://127.0.0.1:18864'}}]};
assert.equal(editor.changedTargets().length,1);
r.preview.config=config;
editor.site.config={...config,routes:[{path:'/',upstream:{url:'http://127.0.0.1:19000'}}]};
assert.equal(editor.proposals().length,0);
editor.setupControl(null);
editor.mode='executable';editor.maintainer='root';editor.entryPath='/opt/legacy/manage';editor.allowed=['restart'];
assert.equal(editor.canApprove(),true);
assert.deepEqual(editor.controlSpec(),{suggested_user:'root',working_directory:'/opt/legacy',program:'./manage',actions:{restart:['restart']}});
for (const m of [
 {program:'/usr/bin/docker',arguments:['compose'],unit:'music'},
 {program:'/usr/bin/docker',unit:'music'},
 {program:'/usr/bin/systemctl',unit:'music.service'},
 {program:'/usr/bin/pm2',unit:'music'},
 {program:'/usr/bin/python3',working_directory:'/srv/legacy',arguments:['./manage.py']},
 {program:'./manage',working_directory:'/srv/legacy'}
]){
 const proposal={...m,suggested_user:'root',actions:{status:['status'],restart:['restart']}};
 editor.setupControl({id:'reg',preview:{proposal}});
 assert.deepEqual(editor.controlSpec(),proposal);
 assert(!editor.describe(proposal).includes('undefined'));
}

const questions=[],answers=[];
async function confirmModal(message,options){
 assert.equal(options.topLayer,true);
 questions.push(message);
 return answers.shift()??false;
}
(async()=>{
 const e=proxyEditor();
 e.form.config.https=false;
 e.site={domain:'music.example.com',aliases:[],config,revision:1};
 e.control={approval:'approved',domains:[e.site.domain]};
 e.registrations=[r];
 let writes=0;
 e.run=()=>{writes++};
 await e.removeCandidate(r);
 await e.manage('revoke');
 await e.write('delete');
 await e.write('remove');
 await e.save();
 assert.equal(e.restore,undefined);
 assert.ok(questions.at(-1).includes('proxy.previous')&&questions.at(-1).includes('proxy.next'));
 await e.write('edit',{config:{...config,routes:[]}});
 assert.deepEqual(questions.map(q=>['candidate_confirm','control_revoke','remove_warning','cert_warning','http','control_unbind'].find(k=>q.includes('proxy.'+k))),
   ['candidate_confirm','control_revoke','remove_warning','cert_warning','http','control_unbind']);
 assert.equal(writes,0);
 assert.equal(e.registrations[0],r);
 answers.push(true);
 await e.removeCandidate(r);
 assert.equal(writes,1);
 const logs=proxyEditor();
 logs.site={domain:'test.example',aliases:[],config:{...config,log_mode:'basic',error_log:false,log_retention_days:7}};
 logs.logRetentionDays=14;
 logs.form.domain='pending.example';
 logs.write=async(action,draft)=>{
   assert.equal(action,'logs');
   assert.deepEqual(draft,{config:{log_mode:'basic',error_log:false,log_retention_days:14}});
 };
 await logs.saveLogRetention();
 assert.equal(logs.logRetentionDays,7);
 assert.equal(logs.site.config.log_retention_days,7);
 const worker=proxyEditor();
 await worker.run(async()=>{});
 assert.equal(notices.length,0);
 await worker.run(async()=>{
   await new Promise(resolve=>setTimeout(resolve,450));
   assert.equal(worker.busy,true);
   assert.equal(notices[0].options.persistent,true);
   assert.equal(notices[0].removed,false);
   throw new Error('offline');
 });
 assert.equal(worker.busy,false);
 assert.equal(notices[0].removed,true);
 assert.equal(notices.length,2);
 assert.equal(notices[1].type,'error');

 const snapshot={public_url:'',entry_enabled:false,configuration_revision:7,routes:config.routes};
 let copied=[],fail=false;
 const handoff=proxyEditor();
 handoff.id='demo';
 handoff.site={config};
 global.api=async path=>{
   assert.equal(path,'/proxy/sites/demo/access-info');
   if(fail)throw new Error('offline');
   return {data:snapshot};
 };
 Object.defineProperty(global,'navigator',{value:{clipboard:{writeText:async text=>copied.push(text)}}});
 await handoff.handoff();
 assert.deepEqual(handoff.access,snapshot);
 const [instructions,scope,json]=handoff.summary.split(/\n\nproxy.access_snapshot\n\n|^proxy.ai\n\n/);
 assert.equal(instructions,'');
 assert.match(scope,/SSL certificates/);
 assert.match(scope,/CDN real client IP/);
 assert.match(scope,/Request protection and banned IPs/);
 assert.doesNotMatch(scope,/WordPress inventory and updates|machine_entries|server_ai_policy/);
 assert.deepEqual(JSON.parse(json),snapshot);
 await handoff.copyHandoff();
 assert.deepEqual(copied,[handoff.summary]);
 let selected=false;
 handoff.$refs={promptPreview:{open:false,querySelector:()=>({select(){selected=true}})}};
 navigator.clipboard.writeText=async()=>{throw new Error('unavailable')};
 await handoff.copyHandoff();
 assert.equal(handoff.$refs.promptPreview.open,true);
 assert.equal(selected,true);
 fail=true;
 await handoff.handoff();
 assert.equal(handoff.access,null);
 assert.equal(handoff.summary,'');
 await handoff.copyHandoff();
 assert.equal(copied.length,1);
})().catch(e=>{console.error(e);process.exitCode=1});

`
	if b, err := exec.Command(node, "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
}

func TestProxyHTTPDefaultNotice(t *testing.T) {
	const page = "website_proxy.html"
	tmpl := parseTemplates(t)
	for _, conflict := range []bool{true, false} {
		data := testPageData(pageTemplates[page])
		data["HTTPDefaultConflict"] = conflict
		var out bytes.Buffer
		if err := tmpl.ExecuteTemplate(&out, page, data); err != nil {
			t.Fatal(err)
		}
		msg := i18n.T(i18n.DefaultLang, "proxy.http_default_conflict")
		if strings.Contains(out.String(), msg) != conflict {
			t.Fatalf("default host notice for conflict=%v", conflict)
		}
	}
}

func TestFPMQueueAndAISetupGuidance(t *testing.T) {
	for _, lang := range []string{i18n.DefaultLang, i18n.English} {
		data := testPageData("websites_detail_content")
		data["Lang"] = lang
		data["MessagesJSON"] = i18n.MessagesJSON(lang, i18nKeys)
		var page bytes.Buffer
		if err := parseTemplates(t).ExecuteTemplate(&page, "website_detail.html", data); err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"/fpm-queue", "/test/software", "aiBusyFailed = true", "fpmQueue?.congested", i18n.T(lang, "ai_development.restart_hint"), i18n.T(lang, "website.fpm_queue")} {
			if !strings.Contains(page.String(), want) {
				t.Errorf("%s missing %q", lang, want)
			}
		}
		if strings.Contains(page.String(), "/software/guard/action") {
			t.Error("site setup must not restart shared services")
		}
	}
}

func TestDiagnosticSiteAndSessionChangesDiscardLateResponses(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not available")
	}
	page := renderPage(t, "ai_diagnostics.html", "ai_diagnostics_content")
	match := regexp.MustCompile(`(?s)function aiDiagnosticsPage\(\).*?</script>`).Find(page)
	if match == nil {
		t.Fatal("missing script")
	}
	script := strings.TrimSuffix(string(match), "</script>") + `
const assert = require('node:assert/strict');
const t = k=>k;
const showToast = ()=>{};
(async()=>{
 for (const action of ['loadSession','fetchSessions','fetchMessages','sendFollowup','runDiagnosis']){
  const view=aiDiagnosticsPage();
  view.selectedSiteID='3';
  view.currentSessionID=81;
  view.followupText='previous site';
  let resolve,reject;
  global.api=()=>new Promise((r,j)=>{resolve=r;reject=j});
  const pending=view[action](81);
  global.api=async()=>({success:true,data:[]});
  view.selectedSiteID='-9';
  await view.onSiteChange();
  if(action==='sendFollowup')reject(Error('late failure'));
  else resolve({success:true,data:{session_id:81,report:{summary:'from A'}}});
  await pending;
  assert.equal(view.currentSessionID,null,action);
  assert.equal(view.report,null,action);
  assert.equal(view.followupText,'',action);
  assert.deepEqual(view.sessions,[],action);
  assert.deepEqual(view.messages,[],action);
  assert.equal(view.error,'',action);
 }
})().catch(e=>{console.error(e);process.exitCode=1});
`
	cmd := exec.Command(node, "-")
	cmd.Stdin = strings.NewReader(script)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
}
