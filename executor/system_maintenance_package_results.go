package executor

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"
)

const packageNoticePrefix = "package-update/"

var systemUpdateGRUBPending = func(ctx context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	packages := []string{"grub-pc", "grub-efi-amd64", "grub-efi-amd64-signed"}
	cmd := exec.CommandContext(ctx, "dpkg-query", append([]string{"-W", "-f=${db:Status-Status}\n"}, packages...)...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 {
			return false, err
		}
		for _, line := range strings.Split(strings.TrimSpace(string(exit.Stderr)), "\n") {
			_, pkg, ok := strings.Cut(line, "dpkg-query: no packages found matching ")
			if !ok || !slices.Contains(packages, pkg) {
				return false, err
			}
		}
	}
	for _, state := range strings.Fields(string(out)) {
		switch state {
		case "half-installed", "unpacked", "half-configured", "triggers-awaited", "triggers-pending":
			return true, nil
		case "installed", "config-files", "not-installed":
		default:
			return false, errors.New("unrecognized GRUB package status")
		}
	}
	return false, nil
}

func SystemUpdateGRUBPending(ctx context.Context) (bool, error) {
	return systemUpdateGRUBPending(ctx)
}

type packageResultWriter interface {
	Exec(string, ...any) (sql.Result, error)
}

func recordPackageMaintenanceFailure(db packageResultWriter, code, pkg string, now time.Time) error {
	target := packageNoticePrefix + code
	if pkg != "" {
		target += "/" + pkg
	}
	threshold := 1
	if code == "installation_sources" || code == "installation_download" || code == "installation_busy" || code == "installation_interrupted" || code == "installation_failed" {
		threshold = 3
	}
	at := now.UTC().Format(time.RFC3339Nano)
	day := now.Format(time.DateOnly)
	if loc, err := currentMaintenanceLocation(); err == nil {
		day = now.In(loc).Format(time.DateOnly)
	}
	_, err := db.Exec(`INSERT INTO system_maintenance_actions(kind,target,status,phase,message_code,requested_at,finished_at,updated_at,attempts,deferred_windows,deferred_window_key)
		VALUES('notice',?,CASE WHEN ?=1 THEN 'failed' ELSE 'pending' END,'install',?,?,?,?,1,1,?)
		ON CONFLICT(kind,target) DO UPDATE SET
			status=CASE WHEN status='failed' OR ?=1 OR (status='pending' AND deferred_window_key=date(excluded.deferred_window_key,'-1 day') AND deferred_windows+1>=?) THEN 'failed' ELSE 'pending' END,
			requested_at=CASE WHEN status='succeeded' THEN excluded.requested_at ELSE requested_at END,
			finished_at=CASE WHEN status='succeeded' THEN excluded.finished_at ELSE finished_at END,
			attempts=attempts+(status='succeeded'),
			deferred_windows=CASE
				WHEN status='succeeded' THEN 1
				WHEN deferred_window_key=excluded.deferred_window_key THEN deferred_windows
				WHEN deferred_window_key=date(excluded.deferred_window_key,'-1 day') THEN MIN(?,deferred_windows+1)
				ELSE 1 END,
			deferred_window_key=excluded.deferred_window_key,
			notified_status=CASE WHEN status='succeeded' THEN '' ELSE notified_status END,
			notify_after=CASE WHEN status='succeeded' THEN '' ELSE notify_after END,
			updated_at=excluded.updated_at`, target, threshold, code, at, at, at, day, threshold, threshold, threshold)
	return err
}

func completePackageMaintenanceNotices(db *sql.DB, code string, checkedAt time.Time) error {
	if db == nil {
		return nil
	}
	_, err := db.Exec(`UPDATE system_maintenance_actions SET status='succeeded',updated_at=CURRENT_TIMESTAMP,notify_after=''
		WHERE kind='notice' AND target LIKE ? AND status IN ('failed','pending') AND (message_code=? OR (?='' AND message_code<>'installation_sources')) AND julianday(updated_at)<=julianday(?)`, packageNoticePrefix+"%", code, code, checkedAt.UTC().Format(time.RFC3339Nano))
	return err
}

func retireLegacyMaintenanceInstallRounds(db *sql.DB, status SystemPackageUpdateStatus) error {
	started, err := time.Parse(time.RFC3339Nano, status.StartedAt)
	if err != nil || status.Status != "success" {
		return nil
	}
	finished, err := time.Parse(time.RFC3339Nano, status.VerifiedAt)
	if err != nil {
		finished = started
	}
	_, err = db.Exec(`UPDATE system_maintenance_actions SET finished_at=?
		WHERE kind='round' AND status IN ('failed','unknown') AND finished_at=''
		AND message_code IN ('installation_interrupted','installation_failed') AND julianday(requested_at)<=julianday(?)`,
		finished.UTC().Format(time.RFC3339Nano), started.Add(2*time.Second).UTC().Format(time.RFC3339Nano))
	return err
}

func finishMaintenanceInstallRound(db *sql.DB, round systemMaintenanceAction, status SystemPackageUpdateStatus) error {
	result, code := "unknown", "installation_interrupted"
	if status.MaintenanceRoundID == round.ID {
		switch {
		case status.Status == "blocked":
			result, code = "failed", "installation_removal"
		case status.Status == "failed" && status.Stage != "interrupted":
			result, code = "failed", status.FailureCode
			if code == "installation_interrupted" {
				result = "unknown"
			}
			if code == "" {
				code = "installation_failed"
			}
		}
	}
	now := maintenanceClock()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updated, err := tx.Exec(`UPDATE system_maintenance_actions SET status=?,message_code=?,finished_at=?,overtime_allowed=0,updated_at=CURRENT_TIMESTAMP
		WHERE id=? AND phase='install' AND status='pending'`, result, code, now.UTC().Format(time.RFC3339Nano), round.ID)
	if err != nil {
		return err
	}
	if n, err := updated.RowsAffected(); err != nil || n == 0 {
		return err
	}
	pkg := ""
	if status.MaintenanceRoundID == round.ID {
		pkg = status.FailurePackage
	}
	if err := recordPackageMaintenanceFailure(tx, code, pkg, now); err != nil {
		return err
	}
	return tx.Commit()
}
