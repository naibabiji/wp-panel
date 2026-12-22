package executor

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/naibabiji/wp-panel/database"
	"github.com/naibabiji/wp-panel/models"
)

// Read-only compatibility with pre-unification local summaries. Keep the
// original file for rollback. The marker commits atomically with its jobs.
type legacyLogSummary struct {
	Report struct {
		models.LogTimingReport
		Start, End                 time.Time
		Requests, Files, UniqueIPs int
		Truncated                  bool
		Status, IPs, Paths         []models.LogAnalysisCount
	}
	Answer string
	Saved  time.Time `json:"saved_at"`
}

func ImportProxyLogHistory() error {
	sites, err := ListProxySites()
	if err != nil {
		return err
	}
	var issues []error
	for _, s := range sites {
		if err := s.importHistory(); err != nil {
			issues = append(issues, err)
		}
	}
	return errors.Join(issues...)
}
func (s ProxySite) importHistory() error {
	dir, err := s.ProxyLogDirectory()
	if err != nil {
		return err
	}
	path := filepath.Join(dir, "analysis.json")
	st, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !singleLogFile(st) || st.Mode().Perm() != 0600 || st.Size() > 8<<20 {
		return errors.New("invalid proxy history")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var records []legacyLogSummary
	if err = json.Unmarshal(b, &records); err != nil {
		return err
	}
	tx, err := database.GetDB().Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec("UPDATE diagnostic_sites SET history_imported=1 WHERE proxy_id=? AND scope=? AND history_imported=0", s.ID, s.LogSiteID)
	if err != nil {
		return err
	}
	if n, e := res.RowsAffected(); e != nil || n == 0 {
		return e
	}
	for i := min(len(records), models.LogHistoryLimit) - 1; i >= 0; i-- {
		item := records[i]
		r := item.Report
		report := models.LogAnalysisReport{SiteID: s.LogSiteID, Domain: s.Primary, StartAt: r.Start, EndAt: r.End, GeneratedAt: item.Saved, AccessRequests: r.Requests, FilesScanned: r.Files, UniqueIPs: r.UniqueIPs, Truncated: r.Truncated, StatusCodes: r.Status, Timing: &r.LogTimingReport, LegacySummary: true}
		raw, e := json.Marshal(report)
		if e != nil {
			return e
		}
		if _, e = tx.Exec(`INSERT INTO log_analysis_jobs(site_id,status,start_at,end_at,local_report_json,ai_analysis,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?)`, s.LogSiteID, models.LogAnalysisCompleted, r.Start, r.End, string(raw), item.Answer, item.Saved, item.Saved); e != nil {
			return e
		}
	}
	return tx.Commit()
}
