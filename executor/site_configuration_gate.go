package executor

import (
	"database/sql"

	"github.com/naibabiji/wp-panel/database"
	"github.com/naibabiji/wp-panel/models"
)

// rejectPausedSiteConfiguration keeps the narrowly scoped configuration
// operations that can recreate an Nginx enabled link closed for paused sites.
func rejectPausedSiteConfiguration(siteID int) *TaskResult {
	return rejectSiteConfiguration(siteID, false)
}

func readSiteConfigurationStatus(siteID int) (models.WebsiteStatus, error) {
	var status models.WebsiteStatus
	err := database.GetDB().QueryRow(`SELECT status FROM websites WHERE id=?`, siteID).Scan(&status)
	return status, err
}

func rejectSiteConfiguration(siteID int, rejectMigrated bool) *TaskResult {
	status, err := readSiteConfigurationStatus(siteID)
	if err != nil {
		if err == sql.ErrNoRows {
			return &TaskResult{Success: false, Message: "网站不存在"}
		}
		return &TaskResult{Success: false, Message: "检查网站状态失败"}
	}
	if status == models.StatusPaused {
		return &TaskResult{Success: false, Message: "网站已暂停，请先启用网站再修改此设置"}
	}
	if rejectMigrated && status == models.StatusMigrated {
		return &TaskResult{Success: false, Message: "网站已搬家，请先恢复源站再修改 SSL 证书"}
	}
	return nil
}
