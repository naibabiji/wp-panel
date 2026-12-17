package executor

import (
	"database/sql"
	"errors"
	"net"
	"sync"
	"time"
)

// Preserve the original cause for local diagnostics. Only fixed keys can
// cross the peer boundary or reach the browser.
type migrationFailure struct {
	code  string
	cause error
}

func (e *migrationFailure) Error() string { return e.cause.Error() }
func (e *migrationFailure) Unwrap() error { return e.cause }

func targetFailureCode(code string) string {
	switch code {
	case "parent_www", "parent_root", "parent_logs", "wordpress", "wp_tables", "wp_url", "wp_files", "http", "transfer", "resources", "database", "files", "wp_config", "runtime", "publish", "activate", "communication", "target":
		return code
	}
	return "target"
}

func migrationFailureCode(scope siteMigrationTaskCleanupScope, cause error) string {
	var failure *migrationFailure
	if errors.As(cause, &failure) {
		return failure.code
	}
	var network net.Error
	var remote *SiteMigrationPeerHTTPError
	if errors.As(cause, &network) || errors.As(cause, &remote) || errors.Is(cause, ErrSiteMigrationPairRejected) || scope.ErrorCode == "target_queue_failed" {
		return "communication"
	}
	if scope.Direction == "source" {
		return "source"
	}
	switch scope.ErrorCode {
	case "target_resource_creation_failed", "target_resource_commit_unknown":
		return "resources"
	case "database_import_failed", "database_reset_failed":
		return "database"
	case "file_publish_failed", "file_reset_failed", "file_owner_failed":
		return "files"
	case "wp_config_rewrite_failed":
		return "wp_config"
	case "runtime_config_failed", "runtime_config_reset_failed", "php_capacity_unavailable":
		return "runtime"
	}
	switch scope.Stage {
	case "preflight_passed", "transferring_files", "transferring_database":
		return "transfer"
	case "preparing_target", "creating_target":
		return "resources"
	case "publishing":
		return "publish"
	case "awaiting_cutover", "activating_target", "activation_runtime_sync":
		return "activate"
	}
	return "target"
}

type SiteMigrationNotice struct {
	Domain, Code  string
	SourceCleaned bool
}

// The router and worker have separate services in the same panel process.
// Keep only transient notices, independent of the ephemeral task rows.
var migrationNotices struct {
	sync.Mutex
	db    *sql.DB
	batch string
	until time.Time
	items []SiteMigrationNotice
}

func (s *SiteMigrationControlService) BeginNoticeBatch(batch string) {
	n := &migrationNotices
	n.Lock()
	defer n.Unlock()
	if n.db != s.db || n.batch != batch {
		n.db = s.db
		n.batch = batch
		n.items = nil
	}
}

func (s *SiteMigrationControlService) rememberFailure(scope siteMigrationTaskCleanupScope, code string, cleaned bool) {
	n := &migrationNotices
	n.Lock()
	defer n.Unlock()
	if n.db != s.db || n.batch != scope.BatchID || time.Now().After(n.until) {
		n.items = nil
	}
	n.db = s.db
	n.batch = scope.BatchID
	n.until = time.Now().Add(30 * time.Minute)
	n.items = append(n.items, SiteMigrationNotice{scope.Domain, code, cleaned})
}

func (s *SiteMigrationControlService) FailureNotices() []SiteMigrationNotice {
	n := &migrationNotices
	n.Lock()
	defer n.Unlock()
	if s == nil || n.db != s.db || time.Now().After(n.until) {
		return nil
	}
	return append([]SiteMigrationNotice(nil), n.items...)
}
