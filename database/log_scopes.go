package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// Scope keys preserve all existing website IDs. A proxy has a stable negative
// key used only by log jobs and AI conversations, never a websites row.
var logScopeSchema = []string{
	`CREATE TABLE IF NOT EXISTS diagnostic_sites(
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 website_id INTEGER UNIQUE REFERENCES websites(id) ON DELETE CASCADE,
 history_imported INTEGER NOT NULL DEFAULT 0,
 proxy_id TEXT UNIQUE REFERENCES proxy_sites(id) ON DELETE CASCADE,
 scope INTEGER GENERATED ALWAYS AS (coalesce(website_id,-id)) STORED UNIQUE,
 CHECK ((website_id IS NOT NULL AND website_id>0 AND proxy_id IS NULL) OR (website_id IS NULL AND proxy_id IS NOT NULL))
 )`,
	`CREATE TRIGGER IF NOT EXISTS diagnostics_new_website AFTER INSERT ON websites BEGIN
 INSERT INTO diagnostic_sites(website_id) VALUES(NEW.id); END`,
	`CREATE TRIGGER IF NOT EXISTS diagnostics_new_proxy AFTER INSERT ON proxy_sites BEGIN
 INSERT INTO diagnostic_sites(proxy_id) VALUES(NEW.id); END`,
	`INSERT INTO diagnostic_sites(website_id) SELECT id FROM websites w WHERE NOT EXISTS (SELECT 1 FROM diagnostic_sites d WHERE d.website_id=w.id)`,
	`INSERT INTO diagnostic_sites(proxy_id) SELECT id FROM proxy_sites p WHERE NOT EXISTS (SELECT 1 FROM diagnostic_sites d WHERE d.proxy_id=p.id)`,
	`CREATE VIEW IF NOT EXISTS diagnostic_domains AS SELECT scope id,coalesce(w.domain,n.name) domain FROM diagnostic_sites d
 LEFT JOIN websites w ON w.id=d.website_id LEFT JOIN proxy_names n ON n.site_id=d.proxy_id AND n.role='primary'`,
}

// SQLite cannot replace a foreign key in place. Pin a single connection for
// the transactional rebuild and verify the affected relationships before committing.
func upgradeLogScopes() (result error) {
	ctx := context.Background()
	conn, err := DB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err = conn.ExecContext(ctx, "PRAGMA foreign_keys=OFF"); err != nil {
		return err
	}
	defer func() {
		_, e := conn.ExecContext(ctx, "PRAGMA foreign_keys=ON")
		result = errors.Join(result, e)
	}()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists int
	if err = tx.QueryRow("SELECT count(*) FROM pragma_table_info('websites') WHERE name='nginx_error_log'").Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		if _, err = tx.Exec("ALTER TABLE websites ADD COLUMN nginx_error_log INTEGER NOT NULL DEFAULT 1"); err != nil {
			return err
		}
		// Keep inherited error handling for previously installed sites.
		if _, err = tx.Exec("UPDATE websites SET nginx_error_log=-1"); err != nil {
			return err
		}
	}
	for _, table := range []string{"log_analysis_jobs", "ai_sessions"} {
		var ddl string
		err = tx.QueryRow("SELECT sql FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&ddl)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return err
		}
		if strings.Contains(ddl, "REFERENCES diagnostic_sites(scope)") {
			continue
		}
		if !strings.Contains(ddl, "REFERENCES websites(id)") {
			return fmt.Errorf("unknown %s schema", table)
		}
		var seq int64
		if err = tx.QueryRow("SELECT coalesce(max(seq),0) FROM sqlite_sequence WHERE name=?", table).Scan(&seq); err != nil {
			return err
		}
		create := strings.Replace(ddl, "REFERENCES websites(id)", "REFERENCES diagnostic_sites(scope)", 1)
		for _, q := range []string{"CREATE TEMP TABLE " + table + "_upgrade AS SELECT * FROM " + table, "DROP TABLE " + table, create, "INSERT INTO " + table + " SELECT * FROM " + table + "_upgrade", "DROP TABLE " + table + "_upgrade"} {
			if _, err = tx.Exec(q); err != nil {
				return err
			}
		}
		if _, err = tx.Exec("UPDATE sqlite_sequence SET seq=max(seq,?) WHERE name=?", seq, table); err != nil {
			return err
		}
		for _, stmt := range migrations {
			if strings.HasPrefix(stmt, "CREATE INDEX IF NOT EXISTS idx_"+table+"_") {
				if _, err = tx.Exec(stmt); err != nil {
					return err
				}
			}
		}
	}
	var bad string
	// Include children of rebuilt tables, but leave unrelated legacy rows intact.
	err = tx.QueryRow(`SELECT "table" FROM pragma_foreign_key_check
		WHERE "table" IN ('diagnostic_sites','ai_sessions','log_analysis_jobs')
		   OR parent IN ('diagnostic_sites','ai_sessions','log_analysis_jobs')
		LIMIT 1`).Scan(&bad)
	if err == nil {
		return fmt.Errorf("foreign key check failed for %s", bad)
	}
	if err != sql.ErrNoRows {
		return err
	}
	return tx.Commit()
}
