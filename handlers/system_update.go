package handlers

import (
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/naibabiji/wp-panel/config"
	"github.com/naibabiji/wp-panel/database"
	"github.com/naibabiji/wp-panel/executor"
	"github.com/naibabiji/wp-panel/i18n"
	"github.com/naibabiji/wp-panel/models"

	"github.com/gin-gonic/gin"
)

type SystemUpdateHandler struct {
	Config *config.Config
}

type systemPackage struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Repo    string `json:"repo"`
}

var sysPkgCache struct {
	mu       sync.Mutex
	expireAt time.Time
	pkgs     []systemPackage
}

var refreshSystemPackageSources = executor.RefreshSystemPackageIndexes
var listUpgradableSystemPackages = getUpgradablePackages

func (h *SystemUpdateHandler) Check(c *gin.Context) {
	sysPkgCache.mu.Lock()
	if c.Query("fresh") != "1" && time.Now().Before(sysPkgCache.expireAt) {
		pkgs := sysPkgCache.pkgs
		sysPkgCache.mu.Unlock()
		c.JSON(http.StatusOK, models.SuccessResponse(gin.H{
			"packages": pkgs,
			"count":    len(pkgs),
		}))
		return
	}
	sysPkgCache.mu.Unlock()

	pkgs, err := listUpgradableSystemPackages()
	if err != nil {
		c.JSON(http.StatusBadGateway, models.ErrorResponse(i18n.TE(c.Request, "settings.system_update_check_failed")))
		return
	}

	cacheSystemPackages(pkgs)

	c.JSON(http.StatusOK, models.SuccessResponse(gin.H{
		"packages": pkgs,
		"count":    len(pkgs),
	}))
}

func (h *SystemUpdateHandler) Refresh(c *gin.Context) {
	if status := executor.ReconcileSystemPackageUpdateStatus(h.Config); status.Status == "running" {
		c.JSON(http.StatusConflict, models.ErrorResponse(i18n.TE(c.Request, "settings.system_update_already_running")))
		return
	}
	if err := refreshSystemPackageSources(); err != nil {
		c.JSON(http.StatusBadGateway, models.ErrorResponse(i18n.TE(c.Request, "settings.system_update_check_failed")))
		return
	}
	pkgs, err := listUpgradableSystemPackages()
	if err != nil {
		c.JSON(http.StatusBadGateway, models.ErrorResponse(i18n.TE(c.Request, "settings.system_update_check_failed")))
		return
	}
	cacheSystemPackages(pkgs)
	c.JSON(http.StatusOK, models.SuccessResponse(gin.H{
		"packages": pkgs,
		"count":    len(pkgs),
	}))
}

func cacheSystemPackages(pkgs []systemPackage) {
	sysPkgCache.mu.Lock()
	sysPkgCache.expireAt = time.Now().Add(5 * time.Minute)
	sysPkgCache.pkgs = pkgs
	sysPkgCache.mu.Unlock()
}

func (h *SystemUpdateHandler) Update(c *gin.Context) {
	status, err := executor.StartSystemPackageUpdate(h.Config)
	if err != nil {
		if strings.Contains(err.Error(), "正在执行") {
			c.JSON(http.StatusConflict, models.ErrorResponse(i18n.TE(c.Request, "settings.system_update_already_running")))
			return
		}
		c.JSON(http.StatusInternalServerError, models.ErrorResponse(i18n.TE(c.Request, "settings.system_update_start_failed")))
		return
	}
	c.JSON(http.StatusAccepted, models.SuccessResponse(systemUpdateStatusResponse(c, status)))
}

func (h *SystemUpdateHandler) Status(c *gin.Context) {
	status := executor.ReconcileSystemPackageUpdateStatus(h.Config)
	if status.Status == "success" {
		sysPkgCache.mu.Lock()
		sysPkgCache.expireAt = time.Time{}
		sysPkgCache.pkgs = nil
		sysPkgCache.mu.Unlock()
		executor.ClearSystemUpdateAlertCache()
	}
	response := systemUpdateStatusResponse(c, status)
	if pending, err := executor.SystemUpdateGRUBPending(c.Request.Context()); err == nil {
		response["grub_pending"] = pending
	}
	c.JSON(http.StatusOK, models.SuccessResponse(response))
}

func systemUpdateStatusResponse(c *gin.Context, status executor.SystemPackageUpdateStatus) gin.H {
	message := ""
	if status.MessageKey != "" {
		message = i18n.TE(c.Request, status.MessageKey)
	}
	if status.FailureCode != "" && status.Status == "failed" {
		message = i18n.TE(c.Request, executor.SystemMaintenanceReasonKey(status.FailureCode))
		if status.FailurePackage != "" {
			message = status.FailurePackage + " · " + message
		}
	}
	policy, policyErr := executor.ReadSystemMaintenancePolicy(database.GetDB())
	actions, actionsErr := executor.SystemMaintenanceActions()
	views := make([]gin.H, 0, len(actions))
	for _, a := range actions {
		if a.Kind == "notice" && strings.HasPrefix(a.Target, "package-update/") {
			continue
		}
		display := strings.TrimSuffix(a.Target, ".service")
		switch a.Kind {
		case "round":
			display = i18n.TE(c.Request, "settings.maintenance_round")
		case "notice":
			display = i18n.TE(c.Request, "settings.maintenance_migration_notice")
		case "reboot":
			display = i18n.TE(c.Request, "settings.maintenance_reboot")
			if parts := strings.Split(a.Target, "/"); len(parts) > 1 && parts[0] == "kernel" {
				display = i18n.TE(c.Request, "settings.maintenance_reboot_kernel", i18n.P{"version": parts[1]})
			}
		}
		views = append(views, gin.H{"id": a.ID, "kind": a.Kind, "target": display, "status": a.Status, "reason": i18n.TE(c.Request, executor.SystemMaintenanceReasonKey(a.MessageCode)), "requested_at": a.RequestedAt, "retry_pending": a.RetryPending})
	}
	return gin.H{
		"maintenance_policy":                   policy,
		"maintenance_actions":                  views,
		"maintenance_notifications_configured": executor.SystemMaintenanceNotificationsConfigured(),
		"maintenance_inspection":               executor.SnapshotSystemMaintenanceInspection(),
		"maintenance_unavailable":              policyErr != nil || actionsErr != nil,
		"id":                                   status.ID,
		"status":                               status.Status,
		"stage":                                status.Stage,
		"message":                              message,
		"message_key":                          status.MessageKey,
		"started_at":                           status.StartedAt,
		"updated_at":                           status.UpdatedAt,
		"removal_packages":                     status.RemovalPackages,
		"reboot_required":                      status.RebootRequired,
	}
}

func (h *SystemUpdateHandler) Logs(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, models.SuccessResponse(gin.H{"tasks": executor.SystemUpdateLogs(h.Config)}))
}

func (h *SystemUpdateHandler) Log(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	id := c.Param("id")
	logFile, err := executor.OpenSystemUpdateLog(h.Config, id)
	if err != nil {
		c.JSON(http.StatusNotFound, models.ErrorResponse(i18n.TE(c.Request, "settings.system_update_log_missing")))
		return
	}
	defer logFile.Close()
	if c.Query("diagnostic") == "1" {
		summary, err := executor.SystemUpdateDiagnostic(logFile)
		if err != nil {
			c.JSON(http.StatusInternalServerError, models.ErrorResponse(i18n.TE(c.Request, "settings.system_update_log_missing")))
			return
		}
		c.JSON(http.StatusOK, models.SuccessResponse(gin.H{"text": summary}))
		return
	}
	c.Header("Content-Type", "text/plain; charset=utf-8")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="system-update-%s.log"`, id))
	_, _ = io.Copy(c.Writer, logFile)
}

func (h *SystemUpdateHandler) RetryMaintenance(c *gin.Context) {
	var req struct {
		ID int64 `json:"id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.ID < 1 {
		c.JSON(http.StatusBadRequest, models.ErrorResponse(i18n.TE(c.Request, "common.invalid_params")))
		return
	}
	if err := executor.RetrySystemMaintenance(req.ID); err != nil {
		c.JSON(http.StatusConflict, models.ErrorResponse(i18n.TE(c.Request, "settings.maintenance_retry_unavailable")))
		return
	}
	c.JSON(http.StatusAccepted, models.SuccessResponse(gin.H{"message": i18n.TE(c.Request, "settings.maintenance_retry_accepted")}))
}

func getUpgradablePackages() ([]systemPackage, error) {
	out, err := exec.Command("apt", "list", "--upgradable").Output()
	if err != nil {
		return nil, err
	}

	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	var pkgs []systemPackage
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "Listing...") {
			continue
		}
		parts := strings.SplitN(line, " ", 3)
		if len(parts) < 2 {
			continue
		}
		nameRepo := strings.SplitN(parts[0], "/", 2)
		name := nameRepo[0]
		repo := ""
		if len(nameRepo) > 1 {
			repo = nameRepo[1]
		}
		pkgs = append(pkgs, systemPackage{
			Name:    name,
			Version: parts[1],
			Repo:    repo,
		})
	}
	if pkgs == nil {
		pkgs = []systemPackage{}
	}
	return pkgs, nil
}
