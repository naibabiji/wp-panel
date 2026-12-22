package executor

import (
	"github.com/naibabiji/wp-panel/models"
	"time"
)

type TaskType string

const (
	TaskProxyChange          TaskType = "proxy_change"
	TaskCreateSite           TaskType = "create_site"
	TaskDeleteSite           TaskType = "delete_site"
	TaskPauseSite            TaskType = "pause_site"
	TaskEnableSite           TaskType = "enable_site"
	TaskUpgradeTemplate      TaskType = "upgrade_template"
	TaskRefreshWhitelist     TaskType = "refresh_whitelist"
	TaskBanIP                TaskType = "ban_ip"
	TaskUnbanIP              TaskType = "unban_ip"
	TaskEnableSSL            TaskType = "enable_ssl"
	TaskRemoveSSL            TaskType = "remove_ssl"
	TaskChangeDBPassword     TaskType = "change_db_password"
	TaskUpdateDomains        TaskType = "update_domains"
	TaskSaveNginxCustom      TaskType = "save_nginx_custom"
	TaskSetAccessLogMode     TaskType = "set_access_log_mode"
	TaskSetCDNRealIP         TaskType = "set_cdn_realip"
	TaskSetDocumentRoot      TaskType = "set_document_root"
	TaskRenewSSL             TaskType = "renew_ssl"
	TaskRenderCron           TaskType = "render_cron"
	TaskRunCron              TaskType = "run_cron"
	TaskManualBan            TaskType = "manual_ban"
	TaskCreateBackup         TaskType = "create_backup"
	TaskCreateDatabaseBackup TaskType = "create_database_backup"
	TaskRestoreBackup        TaskType = "restore_backup"
	TaskSetFileLock          TaskType = "set_file_lock"
)

type TaskStatus string

const (
	TaskStatusWaiting TaskStatus = "waiting"
	TaskStatusRunning TaskStatus = "running"
	TaskStatusSuccess TaskStatus = "success"
	TaskStatusFailed  TaskStatus = "failed"
)

type Task struct {
	ID        string
	Type      TaskType
	Payload   interface{}
	Status    TaskStatus
	CreatedAt time.Time
	UpdatedAt time.Time
	Result    *TaskResult
	ResultCh  chan TaskResult
}

type TaskResult struct {
	Success bool
	Message string
	Data    interface{}
	// ErrorCode is populated by capabilities with a stable machine-readable
	// failure contract. Existing tasks may leave it empty.
	ErrorCode string
	// Diagnostic is kept for the private operation log and is never sent to
	// the HTTP/CLI response. Sensitive executor details must not be placed in
	// Message for capability-facing tasks.
	Diagnostic string
}

type CreateSitePayload struct {
	WPInstall models.WPInstallOptions `json:"-"`
	Domain    string
	Aliases   []string
	// InternalSiteName is selected under the site-creation lock. It is not a
	// user input or part of the public request/response contract.
	InternalSiteName   string `json:"-"`
	SSLEnabled         bool
	DBPassword         string
	ExpiresAt          string
	SiteType           string
	DocumentRootSubdir string
	CleanDefaults      bool     `json:"clean_defaults"`
	RemoveUnusedThemes bool     `json:"remove_unused_themes"`
	InstallThemes      []string `json:"install_themes"`
	InstallPlugins     []string `json:"install_plugins"`
}

type DeleteSitePayload struct {
	Site *models.Website
}

type PauseSitePayload struct {
	Site *models.Website
}

type EnableSitePayload struct {
	Site *models.Website
}

type EnableSSLPayload struct {
	Site        *models.Website `json:"-"`
	Mode        string          `json:"mode"`
	Certificate string          `json:"certificate"`
	PrivateKey  string          `json:"private_key"`
}

type RemoveSSLPayload struct {
	Site *models.Website `json:"-"`
}

type ChangeDBPasswordPayload struct {
	Site        *models.Website `json:"-"`
	NewPassword string          `json:"new_password"`
}

type UpdateDomainsPayload struct {
	Site         *models.Website `json:"-"`
	NewDomain    string          `json:"new_domain"`
	Aliases      []string        `json:"aliases"`
	OldWPSiteURL string          `json:"old_wp_site_url,omitempty"`
	OldWPHomeURL string          `json:"old_wp_home_url,omitempty"`
	NewWPSiteURL string          `json:"new_wp_site_url,omitempty"`
	NewWPHomeURL string          `json:"new_wp_home_url,omitempty"`
}

type SaveNginxCustomPayload struct {
	Site       *models.Website `json:"-"`
	PreContent string          `json:"pre_content"`
	Content    string          `json:"content"`
}

type SetAccessLogModePayload struct {
	ErrorLog *bool
	Site     *models.Website `json:"-"`
	Mode     string          `json:"mode"`
}

type SetCDNRealIPPayload struct {
	Site     *models.Website `json:"-"`
	Enabled  bool            `json:"enabled"`
	GroupIDs []int           `json:"group_ids"`
}

type SetDocumentRootPayload struct {
	Site               *models.Website `json:"-"`
	DocumentRootSubdir string          `json:"document_root_subdir"`
}

type SetFileLockPayload struct {
	Site    *models.Website `json:"-"`
	Enabled bool            `json:"enabled"`
	Mode    string          `json:"mode"`
}

type RunCronPayload struct {
	JobID         int    `json:"job_id"`
	Name          string `json:"name"`
	ConfirmPaused bool   `json:"confirm_paused"`
}

type ManualBanPayload struct {
	IP       string `json:"ip"`
	Duration int    `json:"duration"`
}

type CreateBackupPayload struct {
	Site *models.Website `json:"-"`
	Auto bool            `json:"auto"`
}

type RestoreBackupPayload struct {
	Site             *models.Website `json:"-"`
	Filename         string          `json:"filename"`
	FilePath         string          `json:"file_path"`
	UpdateBackupPath string          `json:"-"`
	ExpectedSHA256   string          `json:"-"`
	RemoveFileAfter  bool            `json:"remove_file_after"`
	sqlProgress      sqlRestoreProgress
}

func (p *RestoreBackupPayload) SQLProgress() *SQLRestoreProgress {
	return p.sqlProgress.snapshot()
}
