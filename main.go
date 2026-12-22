package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math/big"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/naibabiji/wp-panel/collector"
	"github.com/naibabiji/wp-panel/config"
	"github.com/naibabiji/wp-panel/database"
	"github.com/naibabiji/wp-panel/executor"
	"github.com/naibabiji/wp-panel/middleware"
	"github.com/naibabiji/wp-panel/router"

	"golang.org/x/crypto/bcrypt"
)

var (
	Version   = "dev"
	BuildTime = "unknown"
)

const wpCoreUpdateWorkerShutdownTimeout = 30 * time.Second

type wpCoreUpdateWorkerLifecycle interface {
	Start() error
	Stop(context.Context) error
}

type wpCoreUpdateWorkerFactory func(*config.Config) (wpCoreUpdateWorkerLifecycle, error)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "app" {
		os.Exit(executor.RegistrationCLI(os.Args[2:]))
	}
	configPath := flag.String("config", "/www/server/panel/config.json", "配置文件路径")
	resetPass := flag.String("passwd", "", "重置管理员密码（8位以上）")
	resetAdmin := flag.Bool("reset-admin", false, "一键重置管理员账号密码")
	refreshWhitelist := flag.Bool("refresh-whitelist", false, "手动触发白名单刷新")
	unbanAll := flag.Bool("unban-all", false, "一键清空所有IP封禁记录")
	banIPNginx := flag.String("banip-nginx", "", "将指定 IP 加入 Nginx 黑名单")
	unbanIPNginx := flag.String("unbanip-nginx", "", "从 Nginx 黑名单移除指定 IP")
	recordFail2banIP := flag.String("record-fail2ban", "", "记录 Fail2ban 封禁 IP")
	banJail := flag.String("ban-jail", "", "Fail2ban jail 名称")
	banTime := flag.Int("ban-bantime", 0, "Fail2ban 本次封禁秒数")
	banCount := flag.Int("ban-count", 0, "Fail2ban 累计封禁次数")
	banRestored := flag.Bool("ban-restored", false, "Fail2ban 重启恢复事件")
	unbanFail2banIP := flag.String("unban-fail2ban", "", "记录 Fail2ban 解封 IP")
	fileBackup := flag.String("file-backup", "", "执行文件备份: siteID:mode")
	runScheduledCron := flag.Int("run-scheduled-cron", 0, "内部使用：执行 WP Panel 受管计划任务")
	runAutoBackup := flag.Bool("run-auto-backup", false, "手动触发自动备份（测试用）")
	showInfo := flag.Bool("info", false, "查看面板信息")
	showCapabilities := flag.Bool("capabilities", false, "输出当前面板能力 manifest")
	capabilitiesJSON := flag.Bool("json", false, "以 JSON 输出能力 manifest")
	showStatus := flag.Bool("status", false, "只读输出当前面板状态")
	showSitesList := flag.Bool("sites-list", false, "只读输出网站列表")
	siteShowDomain := flag.String("site-show", "", "只读输出指定域名的网站状态")
	sslStatusDomain := flag.String("ssl-status", "", "只读输出指定域名的 SSL 状态")
	backupListDomain := flag.String("backup-list", "", "只读输出指定域名的备份列表")
	sitePauseDomain := flag.String("site-pause", "", "暂停指定网站（服务器级 AI CLI）")
	siteResumeDomain := flag.String("site-resume", "", "启用指定网站（服务器级 AI CLI）")
	siteCacheClearDomain := flag.String("site-cache-clear", "", "清理指定网站 FastCGI 页面缓存（服务器级 AI CLI）")
	siteDatabaseBackupDomain := flag.String("site-database-backup", "", "创建指定网站数据库备份（服务器级 AI CLI）")
	siteCreateDomain := flag.String("site-create", "", "创建基础 WordPress 网站（服务器级 AI CLI）")
	siteCreateAliases := flag.String("site-aliases", "", "基础建站的附加域名，逗号分隔")
	siteStateDryRun := flag.Bool("dry-run", false, "生成网站暂停/启用计划，不执行变更")
	siteCacheClearDryRun := siteStateDryRun
	siteStatePlanDigest := flag.String("plan-digest", "", "执行已确认的网站暂停/启用计划")
	repairConfigCheck := flag.Bool("repair-config-check", false, "内部使用：只读校验 repair 配置")
	updateWatchdog := flag.String("update-watchdog", "", "内部使用：面板更新健康检查守护")
	panelDBRestorePlan := flag.String("panel-db-restore-plan", "", "内部使用：执行面板数据库恢复计划")
	systemPackageUpdatePlan := flag.String("system-package-update-plan", "", "内部使用：执行系统软件包更新计划")
	flag.Parse()
	if isBareJSONInvocation(os.Args[1:]) {
		fmt.Fprintln(os.Stderr, "--json 不能单独使用；请指定 --capabilities 或一个明确的查询/操作命令")
		os.Exit(2)
	}
	flagWasSet := func(name string) bool {
		found := false
		flag.Visit(func(item *flag.Flag) {
			if item.Name == name {
				found = true
			}
		})
		return found
	}
	if *systemPackageUpdatePlan != "" {
		if err := executor.RunSystemPackageUpdatePlan(*systemPackageUpdatePlan); err != nil {
			log.Printf("系统软件包更新失败: %v", err)
			os.Exit(1)
		}
		return
	}
	if *panelDBRestorePlan != "" {
		if err := executor.RunPanelDBRestorePlan(*panelDBRestorePlan); err != nil {
			log.Printf("面板数据库恢复失败: %v", err)
			os.Exit(1)
		}
		return
	}

	if *repairConfigCheck {
		result, err := config.CheckRepairConfig(*configPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := json.NewEncoder(os.Stdout).Encode(result); err != nil {
			fmt.Fprintln(os.Stderr, "repair_config_output_failed")
			os.Exit(1)
		}
		return
	}
	if *showCapabilities {
		data, err := executor.BuildPanelCapabilitiesJSON(Version)
		if err != nil {
			if *capabilitiesJSON {
				_ = json.NewEncoder(os.Stdout).Encode(map[string]any{
					"ok":         false,
					"error_code": "manifest_invalid",
					"error":      err.Error(),
				})
			} else {
				fmt.Fprintf(os.Stderr, "能力 manifest 无效: %v\n", err)
			}
			os.Exit(1)
		}
		if *capabilitiesJSON {
			fmt.Println(string(data))
			return
		}
		var summary struct {
			PanelVersion    string            `json:"panel_version"`
			ManifestVersion int               `json:"manifest_version"`
			ManifestSHA256  string            `json:"manifest_sha256"`
			CapabilitySync  string            `json:"capability_sync"`
			Capabilities    []json.RawMessage `json:"capabilities"`
		}
		if err := json.Unmarshal(data, &summary); err != nil {
			fmt.Fprintf(os.Stderr, "能力 manifest 输出失败: %v\n", err)
			os.Exit(1)
		}
		counts := map[string]int{"read_only": 0, "ai_write": 0, "human_panel": 0}
		machineEntryCount := 0
		machineEntryCounts := map[string]int{"read_only": 0, "ai_write": 0}
		for _, raw := range summary.Capabilities {
			var capability struct {
				Audiences struct {
					Server struct {
						Interaction string `json:"interaction"`
					} `json:"server"`
				} `json:"audiences"`
				MachineEntries []struct {
					Mode string `json:"mode"`
				} `json:"machine_entries"`
			}
			if json.Unmarshal(raw, &capability) == nil {
				if _, ok := counts[capability.Audiences.Server.Interaction]; ok {
					counts[capability.Audiences.Server.Interaction]++
				}
				machineEntryCount += len(capability.MachineEntries)
				for _, entry := range capability.MachineEntries {
					if _, ok := machineEntryCounts[entry.Mode]; ok {
						machineEntryCounts[entry.Mode]++
					}
				}
			}
		}
		fmt.Printf("WP Panel capabilities\n版本: %s\nManifest: %d\n同步: %s\n指纹: %s\n能力数量: %d\n交互类型: read_only=%d, ai_write=%d, human_panel=%d\n机器入口数量: %d（read_only=%d, ai_write=%d）\n说明: 交互类型统计能力条目；机器入口统计可执行命令，一个能力可包含多个入口。\nJSON: wpp capabilities --json\n", summary.PanelVersion, summary.ManifestVersion, summary.CapabilitySync, summary.ManifestSHA256, len(summary.Capabilities), counts["read_only"], counts["ai_write"], counts["human_panel"], machineEntryCount, machineEntryCounts["read_only"], machineEntryCounts["ai_write"])
		return
	}

	if *banIPNginx != "" || *unbanIPNginx != "" || *recordFail2banIP != "" || *unbanFail2banIP != "" {
		handleFail2banCLI(*configPath, *banIPNginx, *unbanIPNginx, *recordFail2banIP, *unbanFail2banIP, *banJail, *banTime, *banCount, *banRestored)
		return
	}

	cfg, err := config.LoadConfig(*configPath)
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}

	if *showInfo {
		fmt.Println("WP Panel 面板信息")
		fmt.Println("─────────────────")
		if BuildTime != "" && BuildTime != "unknown" {
			displayTime := BuildTime
			if bt, err := time.Parse(time.RFC3339, BuildTime); err == nil {
				tz := getSysTimezone()
				if loc, err := time.LoadLocation(tz); err == nil {
					displayTime = bt.In(loc).Format("2006-01-02 15:04:05")
				} else {
					displayTime = bt.Local().Format("2006-01-02 15:04:05")
				}
			}
			fmt.Printf("版本: %s (构建: %s)\n", Version, displayTime)
		} else {
			fmt.Printf("版本: %s\n", Version)
		}
		fmt.Printf("HTTPS 端口: %d\n", cfg.Panel.TLSPort)
		fmt.Printf("安全入口: /%s\n", cfg.Panel.RandomSuffix)
		fmt.Printf("数据目录: %s\n", cfg.Panel.DataDir)
		fmt.Printf("配置文件: %s\n", *configPath)
		return
	}

	if *updateWatchdog != "" {
		// Rollback may be needed precisely because the live SQLite database
		// cannot be opened. An optional handle is only for records and mail.
		if err := database.Open(cfg.SQLite.Path); err != nil {
			log.Printf("[更新守护] 无法打开数据库，继续检查及回退: %v", err)
		} else {
			defer database.Close()
		}
		executor.RunUpdateWatchdog(cfg, *updateWatchdog)
		return
	}

	if err := database.Open(cfg.SQLite.Path); err != nil {
		log.Fatalf("打开数据库失败: %v", err)
	}
	defer database.Close()
	cacheCommandRequested := flagWasSet("site-cache-clear")
	databaseBackupCommandRequested := flagWasSet("site-database-backup")
	siteCreateCommandRequested := flagWasSet("site-create")
	siteCreateAliasesRequested := flagWasSet("site-aliases")
	stateCommandRequested := flagWasSet("site-pause") || flagWasSet("site-resume")
	readOnlyCommandRequested := *showStatus || *showSitesList || flagWasSet("site-show") || flagWasSet("ssl-status") || flagWasSet("backup-list")
	if (cacheCommandRequested || databaseBackupCommandRequested || siteCreateCommandRequested) && (stateCommandRequested || readOnlyCommandRequested || (cacheCommandRequested && databaseBackupCommandRequested) || (siteCreateCommandRequested && (cacheCommandRequested || databaseBackupCommandRequested))) {
		writeSiteStateCLIError("plan_invalid", "不能同时指定多个网站操作或查询命令")
		os.Exit(2)
	}
	if siteCreateAliasesRequested && !siteCreateCommandRequested {
		writeSiteStateCLIError("plan_invalid", "--site-aliases 只能与 --site-create 一起使用")
		os.Exit(2)
	}
	if stateCommandRequested && readOnlyCommandRequested {
		writeSiteStateCLIError("plan_invalid", "不能同时指定网站写操作和只读查询命令")
		os.Exit(2)
	}
	if siteCreateCommandRequested {
		if *siteCreateDomain == "" || (!*siteStateDryRun && *siteStatePlanDigest == "") || (*siteStateDryRun && *siteStatePlanDigest != "") || (!*siteStateDryRun && siteCreateAliasesRequested) {
			writeSiteStateCLIError("plan_invalid", "--dry-run 与 --plan-digest 必须二选一，且必须提供 --site-create <domain>")
			os.Exit(2)
		}
		var result executor.SiteProvisioningResponse
		var createErr error
		if *siteStateDryRun {
			aliases := make([]string, 0)
			for _, alias := range strings.Split(*siteCreateAliases, ",") {
				if strings.TrimSpace(alias) != "" {
					aliases = append(aliases, alias)
				}
			}
			result, createErr = executor.PrepareSiteProvisioningPlan(context.Background(), *siteCreateDomain, aliases, Version)
		} else {
			result, createErr = executor.ExecuteSiteProvisioningPlan(context.Background(), *siteStatePlanDigest, Version)
		}
		if createErr != nil {
			writeSiteStateCLIError(executor.SiteProvisioningErrorCode(createErr), executor.SiteProvisioningPublicErrorMessage(createErr))
			os.Exit(1)
		}
		data, err := json.MarshalIndent(result, "", "  ")
		if err != nil {
			writeSiteStateCLIError("readonly_output_failed", "操作结果输出失败")
			os.Exit(1)
		}
		fmt.Println(string(data))
		return
	}
	if databaseBackupCommandRequested {
		if *siteDatabaseBackupDomain == "" || (!*siteCacheClearDryRun && *siteStatePlanDigest == "") || (*siteCacheClearDryRun && *siteStatePlanDigest != "") {
			writeSiteStateCLIError("plan_invalid", "--dry-run 与 --plan-digest 必须二选一，且必须提供 --site-database-backup <domain>")
			os.Exit(2)
		}
		var result executor.DatabaseBackupResponse
		var backupErr error
		if *siteCacheClearDryRun {
			result, backupErr = executor.PrepareDatabaseBackupPlan(context.Background(), *siteDatabaseBackupDomain, Version)
		} else {
			result, backupErr = executor.ExecuteDatabaseBackupPlan(context.Background(), *siteStatePlanDigest, Version)
		}
		if backupErr != nil {
			writeSiteStateCLIError(executor.DatabaseBackupErrorCode(backupErr), executor.DatabaseBackupPublicErrorMessage(backupErr))
			os.Exit(1)
		}
		data, err := json.MarshalIndent(result, "", "  ")
		if err != nil {
			writeSiteStateCLIError("readonly_output_failed", "操作结果输出失败")
			os.Exit(1)
		}
		fmt.Println(string(data))
		return
	}
	if *siteCacheClearDomain != "" || flagWasSet("site-cache-clear") {
		if !*siteCacheClearDryRun && *siteStatePlanDigest == "" || *siteCacheClearDryRun && *siteStatePlanDigest != "" || *siteCacheClearDomain == "" {
			writeSiteStateCLIError("plan_invalid", "--dry-run 与 --plan-digest 必须二选一，且必须提供 --site-cache-clear <domain>")
			os.Exit(2)
		}
		var result executor.SiteCacheClearResponse
		var cacheErr error
		if *siteCacheClearDryRun {
			result, cacheErr = executor.PrepareSiteCacheClearPlan(context.Background(), *siteCacheClearDomain, Version)
		} else {
			result, cacheErr = executor.ExecuteSiteCacheClearPlan(context.Background(), *siteStatePlanDigest, Version)
		}
		if cacheErr != nil {
			writeSiteStateCLIError(executor.SiteCacheClearErrorCode(cacheErr), cacheErr.Error())
			os.Exit(1)
		}
		data, err := json.MarshalIndent(result, "", "  ")
		if err != nil {
			writeSiteStateCLIError("readonly_output_failed", "操作结果输出失败")
			os.Exit(1)
		}
		fmt.Println(string(data))
		return
	}
	if *sitePauseDomain != "" || *siteResumeDomain != "" || flagWasSet("site-pause") || flagWasSet("site-resume") || *siteStateDryRun || *siteStatePlanDigest != "" {
		if !stateCommandRequested {
			writeSiteStateCLIError("plan_invalid", "必须指定 --site-pause 或 --site-resume")
			os.Exit(2)
		}
		if (flagWasSet("site-pause") == flagWasSet("site-resume")) || (*sitePauseDomain != "" && *siteResumeDomain != "") || (!*siteStateDryRun && *siteStatePlanDigest == "") || (*siteStateDryRun && *siteStatePlanDigest != "") {
			writeSiteStateCLIError("plan_invalid", "--dry-run 与 --plan-digest 必须二选一")
			os.Exit(2)
		}
		action, domain := "pause", *sitePauseDomain
		if *siteResumeDomain != "" || flagWasSet("site-resume") {
			action, domain = "resume", *siteResumeDomain
		}
		var result executor.SiteStatePlanResponse
		var stateErr error
		if *siteStateDryRun {
			result, stateErr = executor.PrepareSiteStatePlan(context.Background(), action, domain, Version)
		} else {
			result, stateErr = executor.ExecuteSiteStatePlan(context.Background(), *siteStatePlanDigest, Version, action)
		}
		if stateErr != nil {
			writeSiteStateCLIError(executor.SiteStateControlErrorCode(stateErr), stateErr.Error())
			os.Exit(1)
		}
		data, err := json.MarshalIndent(result, "", "  ")
		if err != nil {
			writeSiteStateCLIError("readonly_output_failed", "操作结果输出失败")
			os.Exit(1)
		}
		fmt.Println(string(data))
		return
	}
	if *showStatus || *showSitesList || flagWasSet("site-show") || flagWasSet("ssl-status") || flagWasSet("backup-list") {
		var result any
		var readOnlyErr error
		switch {
		case *showStatus:
			result, readOnlyErr = executor.GetReadOnlyPanelStatus(Version)
		case *showSitesList:
			result, readOnlyErr = executor.GetReadOnlySiteList(Version)
		case flagWasSet("site-show"):
			result, readOnlyErr = executor.ReadOnlySiteShow(Version, *siteShowDomain)
		case flagWasSet("ssl-status"):
			result, readOnlyErr = executor.ReadOnlySSLStatusByDomain(Version, *sslStatusDomain)
		case flagWasSet("backup-list"):
			result, readOnlyErr = executor.ReadOnlyBackupListByDomain(Version, *backupListDomain)
		}
		if readOnlyErr != nil {
			_ = json.NewEncoder(os.Stdout).Encode(map[string]any{
				"ok":         false,
				"error_code": executor.ReadOnlyCLIErrorCode(readOnlyErr),
				"error":      executor.ReadOnlyCLIErrorMessage(readOnlyErr),
			})
			os.Exit(1)
		}
		data, err := json.MarshalIndent(result, "", "  ")
		if err != nil {
			_ = json.NewEncoder(os.Stdout).Encode(map[string]any{
				"ok":         false,
				"error_code": "readonly_output_failed",
				"error":      "只读状态输出失败",
			})
			os.Exit(1)
		}
		fmt.Println(string(data))
		return
	}

	// 受管 Cron 的高频短路径：这里只能依赖既有稳定表结构，不能读取需要本次
	// 主服务启动后才完成迁移的新列或新表，也不能触发迁移、插件部署或调度器。
	if *runScheduledCron > 0 {
		result := executor.RunScheduledCron(*runScheduledCron)
		if !result.Success {
			log.Print(result.Message)
			os.Exit(1)
		}
		return
	}

	if err := database.RunMigrations(); err != nil {
		log.Fatalf("数据库迁移失败: %v", err)
	}
	// 先更新插件包，确保后续迁移复制的是最新版本
	executor.EnsureCacheHelperPlugin(PluginFS)
	if err := database.RunUpgrades(); err != nil {
		log.Fatalf("数据库升级失败: %v", err)
	}
	mainServiceMode := isMainServiceMode(startupFlags{
		resetAdmin:       *resetAdmin,
		resetPassword:    *resetPass != "",
		refreshWhitelist: *refreshWhitelist,
		unbanAll:         *unbanAll,
		fileBackup:       *fileBackup != "",
		runAutoBackup:    *runAutoBackup,
	})
	// CLI 短任务不是服务重启，不能收回另一个主进程管理的维护窗口。
	if mainServiceMode {
		maintenanceCtx, stopMaintenance := context.WithCancel(context.Background())
		defer stopMaintenance()
		// Start 同步完成第一轮回锁，然后才启动周期检查；必须先于站点写入和 worker。
		if err := executor.DefaultMaintenanceManager().Start(maintenanceCtx); err != nil {
			log.Printf("维护窗口启动恢复未完成（相关网站将保持写操作门禁并自动重试）: %v", err)
		}
	}
	if mainServiceMode {
		if err := executor.ReconcileCoreUpdateFailures(context.Background(), database.GetDB()); err != nil {
			log.Printf("核对历史 WordPress 核心升级失败记录时出错，保留原有待处理标记: %v", err)
		}
		executor.AutoDeployPluginUpdates(PluginFS)
		// 异步补装不应排在维护窗口启动恢复之前。
		executor.GoSafe(executor.EnsurePHPExifExtension)
		executor.GoSafe(executor.EnsureImageBatchBinaries)
		if err := executor.ProtectSiteRuntimeFiles(cfg); err != nil {
			log.Printf("站点配置与日志权限检查未完成: %v", err)
		}
		executor.GoSafe(executor.RefreshRuntimeSnapshots)
		aiDevelopmentService := executor.NewAIDevelopmentAccessService(database.GetDB())
		if err := aiDevelopmentService.ReconcilePending(context.Background()); err != nil {
			log.Printf("AI 开发授权中间状态恢复失败（相关网站将继续保持操作门禁）: %v", err)
		}
		executor.ResetStuckImageOptimizationJobs()
		executor.FinalizePendingPanelUpdate(cfg, Version)
		executor.SetAIDevelopmentPanelVersion(Version)
		if err := executor.RefreshPanelCapabilityDocuments(Version); err != nil {
			log.Printf("服务器级 AI 能力文档刷新失败（面板继续运行，状态为 stale/failed）: %v", err)
		}
		if err := aiDevelopmentService.RefreshEnabledHandoffs(context.Background()); err != nil {
			log.Printf("AI 开发服务器交接文档刷新失败: %v", err)
		}
	}

	if *resetAdmin {
		resetAllAdmin(cfg, *configPath)
		return
	}

	if *resetPass != "" {
		resetAdminPassword(cfg, *resetPass)
		return
	}

	if *refreshWhitelist {
		executor.InitQueue(cfg)
		log.Printf("白名单刷新结果: %s", executor.RunWhitelistRefresh())
		return
	}

	if *unbanAll {
		// A non-login su may retain a user PATH without Debian's sbin directories.
		if err := os.Setenv("PATH", "/usr/sbin:/usr/bin:/sbin:/bin"); err != nil {
			log.Fatal(err)
		}
		msg, err := executor.UnbanAllIPs()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println(msg)
		return
	}

	if *fileBackup != "" {
		parts := strings.SplitN(*fileBackup, ":", 3)
		if len(parts) >= 2 {
			siteID, _ := strconv.Atoi(parts[0])
			keepCount := 3
			if len(parts) >= 3 {
				keepCount, _ = strconv.Atoi(parts[2])
			}
			if keepCount <= 0 {
				keepCount = 3
			}
			msg, err := executor.ExecuteFileBackup(siteID, parts[1], keepCount)
			if err != nil {
				log.Printf("文件备份失败: %v", err)
				os.Exit(1)
			}
			log.Println(msg)
		}
		return
	}

	if *runAutoBackup {
		executor.RunAutoBackup()
		return
	}

	seedAdminUser(cfg)

	log.Println("数据库初始化完成")
	if reconciled, err := executor.ReconcileInterruptedManualCronJobs(database.GetDB()); err != nil {
		log.Printf("手动计划任务中断状态收敛失败: %v", err)
	} else if reconciled > 0 {
		log.Printf("已收敛 %d 个因面板重启中断的手动计划任务", reconciled)
	}
	if reconciled, err := executor.ReconcileInterruptedLogAnalysisJobs(database.GetDB()); err != nil {
		log.Printf("日志分析中断状态收敛失败: %v", err)
	} else if reconciled > 0 {
		log.Printf("已收敛 %d 个因面板重启中断的日志分析任务", reconciled)
	}
	if reconciled, err := executor.ReconcileMigratedWebsiteStatuses(context.Background(), database.GetDB(), cfg); err != nil {
		log.Printf("已搬家源站状态收敛跳过: %v", err)
	} else if reconciled > 0 {
		log.Printf("已收敛 %d 个历史搬家源站状态", reconciled)
	}

	executor.InitQueue(cfg)
	log.Println("任务队列初始化完成")
	if registration, err := executor.StartRegistration(); err != nil {
		log.Printf("应用登记不可用: %v", err)
	} else {
		defer registration.Close()
	}
	var inventoryWorker *executor.WPInventoryWorker
	var inventoryScheduler *executor.WPInventoryScheduler
	var coreUpdateWorker wpCoreUpdateWorkerLifecycle
	var migrationWorker *executor.SiteMigrationWorker
	if candidate, err := executor.NewWPInventoryWorker(cfg); err != nil {
		log.Println("WordPress 库存后台任务未启动")
	} else if err := candidate.Start(); err != nil {
		log.Println("WordPress 库存后台任务未启动")
	} else {
		inventoryWorker = candidate
		log.Println("WordPress 库存后台任务已启动")
		if scheduler, err := executor.NewWPInventoryScheduler(); err != nil {
			log.Println("WordPress 库存自动刷新未启动")
		} else if err := scheduler.Start(); err != nil {
			log.Println("WordPress 库存自动刷新未启动")
		} else {
			inventoryScheduler = scheduler
			log.Println("WordPress 库存自动刷新已启动")
		}
	}
	if candidate, err := startWPCoreUpdateWorker(cfg, func(cfg *config.Config) (wpCoreUpdateWorkerLifecycle, error) {
		return executor.NewWPCoreUpdateWorker(cfg)
	}); err != nil {
		log.Println("WordPress 更新后台任务未启动")
	} else {
		coreUpdateWorker = candidate
		log.Println("WordPress 更新后台任务已启动")
	}
	if candidate, err := executor.NewSiteMigrationWorker(cfg, Version); err != nil {
		log.Println("网站搬家后台任务未启动")
	} else if err := candidate.Start(); err != nil {
		log.Println("网站搬家后台任务未启动")
	} else {
		migrationWorker = candidate
		log.Println("网站搬家后台任务已启动")
	}

	collector.Start()

	if err := executor.ApplyFail2banSettings(); err != nil {
		log.Printf("Fail2ban 配置应用失败: %v", err)
	}
	executor.EnsureOperationLogRetention()
	if err := executor.ApplyRateLimitSettings(); err != nil {
		log.Printf("Nginx 限速配置跳过: %v", err)
	}
	if err := executor.EnsureLogMap(); err != nil {
		log.Printf("Nginx 日志 map 配置跳过: %v", err)
	}

	if err := executor.ImportProxyLogHistory(); err != nil {
		log.Printf("迁移反代日志历史失败: %v", err)
	}
	executor.GoSafe(executor.RunSiteLogRotation)
	if err := executor.EnsureNginxBannedIPsConfig(); err != nil {
		log.Printf("Nginx 黑名单初始化失败: %v", err)
	}
	if err := executor.EnsureCloudflareRealIPConfig(); err != nil {
		log.Printf("Cloudflare Real IP 配置跳过: %v", err)
	} else if err := executor.ApplyFail2banSettings(); err != nil {
		log.Printf("Cloudflare Real IP 白名单应用跳过: %v", err)
	}
	executor.EnsureFastCGICacheConfig()
	// WordPress safety baseline (idempotent, only writes if not present)
	executor.EnsureWordPressBaseline()
	// 启动时收敛全部 Nginx 和 PHP-FPM 配置；内容与运行状态已一致时由执行器跳过应用。
	executor.GoSafe(func() {
		if err := executor.RegenerateAllSitesNginx(); err != nil {
			log.Printf("Nginx 批量重建部分失败: %v", err)
		}
	})
	executor.GoSafe(func() {
		if err := executor.RegenerateAllSitesFPM(); err != nil {
			log.Printf("PHP-FPM batch rebuild partially failed: %v", err)
		}
	})
	log.Println("Nginx 日志 map 配置已就绪")
	log.Println("FastCGI 缓存配置已就绪")
	log.Println("Fail2ban 配置初始化完成")
	executor.EnsureWPCommand()
	// 远程备份密码认证依赖 sshpass；启动路径只提示，不自动修改服务器软件状态。
	if _, err := exec.LookPath("sshpass"); err != nil {
		log.Println("sshpass 未安装，远程备份密码认证功能不可用；请通过安装脚本或包管理器手动安装")
	}
	executor.StartProcessGuard()
	executor.StartAlertMonitor(Version)
	executor.DefaultWPAnomalyMonitor(cfg)
	executor.StartOOMMonitor()
	executor.StartTelemetry(Version)
	executor.StartPanelAutoUpdateScheduler(Version, *configPath, cfg)
	executor.StartWPPackageAutoUpdateScheduler(cfg)
	executor.StartSystemPackageAutoUpdateScheduler(cfg)
	log.Println("WordPress config baseline ensured")
	log.Println("进程守护已启动")
	log.Println("告警监控已启动")
	log.Println("OOM 事故监控已启动")
	executor.StartAutoBackupScheduler()
	log.Println("自动备份调度器已启动")
	executor.StartRemoteBackupMaintenanceScheduler()
	log.Println("远程备份自动维护调度器已启动")
	executor.StartDBBackupScheduler()
	log.Println("面板数据库备份调度器已启动")
	executor.StartSSLRenewalScheduler()
	log.Println("SSL 自动续期调度器已启动")
	executor.StartWPSecurityEventIngestor()
	log.Println("WordPress 安全探测事件持久化调度器已启动")
	executor.StartFail2banSyncScheduler()
	log.Println("Fail2ban 封禁状态同步调度器已启动")
	go func() {
		for {
			time.Sleep(30 * time.Minute)
			middleware.GlobalSessionStore.CleanExpired()
		}
	}()

	portableImports := executor.NewPortableImports(database.GetDB(), cfg)
	portableCtx, stopPortableImports := context.WithCancel(context.Background())
	defer stopPortableImports()
	portableImports.Start(portableCtx)
	r := router.SetupRouter(cfg, TemplatesFS, StaticFS, Version, *configPath, portableImports)

	if cfg.Panel.TLSPort > 0 && cfg.Panel.TLSCertPath != "" && cfg.Panel.TLSKeyPath != "" {
		go func() {
			addr := fmt.Sprintf(":%d", cfg.Panel.TLSPort)
			log.Printf("WP Panel 启动于端口 %d (HTTPS)", cfg.Panel.TLSPort)
			if err := r.RunTLS(addr, cfg.Panel.TLSCertPath, cfg.Panel.TLSKeyPath); err != nil {
				log.Fatalf("HTTPS 服务启动失败: %v", err)
			}
		}()
	} else {
		go func() {
			addr := fmt.Sprintf(":%d", cfg.Panel.Port)
			log.Printf("WP Panel 启动于端口 %d（HTTP，未配置TLS）", cfg.Panel.Port)
			if err := r.Run(addr); err != nil {
				log.Fatalf("HTTP 服务启动失败: %v", err)
			}
		}()
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("正在关闭面板...")
	executor.GlobalAdminer.DisableAll()
	executor.StopAllImageOptimizationJobsForShutdown(wpCoreUpdateWorkerShutdownTimeout)
	if migrationWorker != nil {
		ctx, cancel := context.WithTimeout(context.Background(), wpCoreUpdateWorkerShutdownTimeout)
		if err := migrationWorker.Stop(ctx); err != nil {
			log.Println("网站搬家后台任务关闭超时")
		}
		cancel()
	}
	if coreUpdateWorker != nil {
		if err := stopWPCoreUpdateWorker(coreUpdateWorker, wpCoreUpdateWorkerShutdownTimeout); err != nil {
			log.Println("WordPress 核心更新后台任务关闭超时")
		}
	}
	if inventoryScheduler != nil {
		if err := inventoryScheduler.Stop(context.Background()); err != nil {
			log.Println("WordPress 库存自动刷新关闭失败")
		}
	}
	if inventoryWorker != nil {
		if err := inventoryWorker.Stop(context.Background()); err != nil {
			log.Println("WordPress 库存后台任务关闭失败")
		}
	}
	executor.StopWPSecurityEventIngestor()
}

type startupFlags struct {
	resetAdmin       bool
	resetPassword    bool
	refreshWhitelist bool
	unbanAll         bool
	fileBackup       bool
	runAutoBackup    bool
}

func isBareJSONInvocation(args []string) bool {
	jsonOnly := false
	for _, arg := range args {
		switch arg {
		case "-json", "--json", "-json=true", "--json=true":
			jsonOnly = true
		default:
			return false
		}
	}
	return jsonOnly
}

func isMainServiceMode(flags startupFlags) bool {
	return !flags.resetAdmin &&
		!flags.resetPassword &&
		!flags.refreshWhitelist &&
		!flags.unbanAll &&
		!flags.fileBackup &&
		!flags.runAutoBackup
}

func startWPCoreUpdateWorker(cfg *config.Config, factory wpCoreUpdateWorkerFactory) (wpCoreUpdateWorkerLifecycle, error) {
	if cfg == nil || factory == nil {
		return nil, fmt.Errorf("invalid core update worker startup")
	}
	worker, err := factory(cfg)
	if err != nil {
		return nil, err
	}
	if worker == nil {
		return nil, fmt.Errorf("core update worker unavailable")
	}
	if err := worker.Start(); err != nil {
		return nil, err
	}
	return worker, nil
}

func stopWPCoreUpdateWorker(worker wpCoreUpdateWorkerLifecycle, timeout time.Duration) error {
	if worker == nil || timeout <= 0 {
		return fmt.Errorf("invalid core update worker shutdown")
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return worker.Stop(ctx)
}

func handleFail2banCLI(configPath, banIP, unbanIP, recordIP, unbanRecordIP, jail string, banTime, banCount int, restored bool) {
	if banIP != "" {
		if err := executor.AddNginxBan(banIP); err != nil {
			log.Fatalf("Nginx 封禁失败: %v", err)
		}
	}
	if unbanIP != "" {
		if err := executor.RemoveNginxBan(unbanIP); err != nil {
			log.Fatalf("Nginx 解封失败: %v", err)
		}
	}
	if recordIP == "" && unbanRecordIP == "" {
		return
	}

	cfg, err := config.LoadConfig(configPath)
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}
	if err := database.Open(cfg.SQLite.Path); err != nil {
		log.Fatalf("打开数据库失败: %v", err)
	}
	defer database.Close()
	if err := database.RunMigrations(); err != nil {
		log.Fatalf("数据库迁移失败: %v", err)
	}
	if recordIP != "" {
		if err := executor.RecordFail2banBan(recordIP, jail, banTime, banCount, restored); err != nil {
			log.Fatalf("Fail2ban 封禁记录失败: %v", err)
		}
	}
	if unbanRecordIP != "" {
		if err := executor.RecordFail2banUnban(unbanRecordIP, jail); err != nil {
			log.Fatalf("Fail2ban 解封记录失败: %v", err)
		}
	}
}

func seedAdminUser(cfg *config.Config) {
	db := database.GetDB()

	var count int
	db.QueryRow("SELECT COUNT(*) FROM admin_users").Scan(&count)
	if count > 0 {
		return
	}

	_, err := db.Exec(
		"INSERT INTO admin_users (username, password_hash) VALUES (?, ?)",
		cfg.Admin.Username, cfg.Admin.PasswordHash,
	)
	if err != nil {
		log.Printf("创建管理员用户失败: %v", err)
		return
	}
	log.Println("管理员用户已从 config.json 初始化")
}

func resetAllAdmin(cfg *config.Config, configPath string) {
	username := "wpadmin"
	webPass := randomString(16)
	basicPass := randomString(16)

	webHash, err := bcrypt.GenerateFromPassword([]byte(webPass), 12)
	if err != nil {
		fmt.Printf("错误: 密码加密失败: %v\n", err)
		os.Exit(1)
	}
	basicHash, err := bcrypt.GenerateFromPassword([]byte(basicPass), 12)
	if err != nil {
		fmt.Printf("错误: 密码加密失败: %v\n", err)
		os.Exit(1)
	}

	// Update SQLite (Web login)
	db := database.GetDB()
	var count int
	db.QueryRow("SELECT COUNT(*) FROM admin_users").Scan(&count)
	if count == 0 {
		_, err = db.Exec("INSERT INTO admin_users (username, password_hash) VALUES (?, ?)", username, string(webHash))
	} else {
		_, err = db.Exec("UPDATE admin_users SET username = ?, password_hash = ?, updated_at = CURRENT_TIMESTAMP WHERE id = 1",
			username, string(webHash))
	}
	if err != nil {
		fmt.Printf("错误: 更新数据库失败: %v\n", err)
		os.Exit(1)
	}

	// Update config.json (BasicAuth)
	data, err := os.ReadFile(configPath)
	if err == nil {
		var cfgMap map[string]map[string]interface{}
		if json.Unmarshal(data, &cfgMap) == nil {
			if ba, ok := cfgMap["basic_auth"]; ok {
				ba["username"] = username
				ba["password_hash"] = string(basicHash)
			}
			if admin, ok := cfgMap["admin"]; ok {
				admin["username"] = username
				admin["password_hash"] = string(webHash)
			}
			if newData, err := json.MarshalIndent(cfgMap, "", "  "); err == nil {
				if err := os.WriteFile(configPath, newData, 0600); err != nil {
					fmt.Printf("错误: 写入配置文件失败: %v\n", err)
					fmt.Println("BasicAuth 密码未更新，请检查配置文件权限")
					os.Exit(1)
				}
			}
		}
	}

	fmt.Println("")
	fmt.Println("═══ 管理员账号已重置 ═══")
	fmt.Println("")
	fmt.Println("已将 BasicAuth 和面板 Web 登录的用户名统一修改为 wpadmin")
	fmt.Println("")
	fmt.Println("BasicAuth 认证（浏览器弹窗，随机入口第一层）：")
	fmt.Printf("  密码: %s\n", basicPass)
	fmt.Println("")
	fmt.Println("面板 Web 登录（页面表单，BasicAuth 通过后）：")
	fmt.Printf("  密码: %s\n", webPass)
	fmt.Println("")
	fmt.Println("⚠  登录后请在「面板设置」中修改密码")
	fmt.Println("═══ ═══════════════════ ═══")
	fmt.Println("")
	fmt.Println("正在重启面板...")
	exec.Command("systemctl", "restart", "wp-panel").Run()
}

func resetAdminPassword(cfg *config.Config, newPass string) {
	if len(newPass) < 8 {
		fmt.Println("错误: 密码至少8位")
		os.Exit(1)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(newPass), 12)
	if err != nil {
		fmt.Printf("错误: 密码加密失败: %v\n", err)
		os.Exit(1)
	}

	db := database.GetDB()

	var count int
	db.QueryRow("SELECT COUNT(*) FROM admin_users").Scan(&count)

	if count == 0 {
		_, err = db.Exec(
			"INSERT INTO admin_users (username, password_hash) VALUES (?, ?)",
			cfg.Admin.Username, string(hash),
		)
	} else {
		_, err = db.Exec(
			"UPDATE admin_users SET password_hash = ?, updated_at = CURRENT_TIMESTAMP WHERE id = 1",
			string(hash),
		)
	}

	if err != nil {
		fmt.Printf("错误: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("管理员密码已重置\n")
	fmt.Printf("  用户名: %s\n", cfg.Admin.Username)
	fmt.Printf("  新密码: %s\n", newPass)
}

func randomString(n int) string {
	const chars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	result := make([]byte, n)
	for i := range result {
		idx, _ := rand.Int(rand.Reader, big.NewInt(int64(len(chars))))
		result[i] = chars[idx.Int64()]
	}
	return string(result)
}

func getSysTimezone() string {
	out, _ := exec.Command("bash", "-c", "timedatectl show --property=Timezone --value 2>/dev/null").CombinedOutput()
	tz := strings.TrimSpace(string(out))
	if tz == "" {
		if data, err := os.ReadFile("/etc/timezone"); err == nil {
			tz = strings.TrimSpace(string(data))
		}
	}
	if tz == "" {
		return "UTC"
	}
	return tz
}

func writeSiteStateCLIError(code, message string) {
	_ = json.NewEncoder(os.Stdout).Encode(map[string]any{
		"ok":         false,
		"error_code": code,
		"error":      message,
	})
}
