package database

import "testing"

func TestUpgradeLogOwnershipPreservesSessionsAndSequence(t *testing.T) {
	openTempDB(t)
	exec := func(q string) {
		t.Helper()
		if _, err := DB.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE TABLE websites (id INTEGER PRIMARY KEY,domain TEXT,access_log_mode TEXT, log_retention_days INTEGER);
 CREATE TABLE proxy_sites(id TEXT PRIMARY KEY);
 CREATE TABLE proxy_names(site_id TEXT,role TEXT,name TEXT);
 CREATE TABLE ai_sessions(id INTEGER PRIMARY KEY AUTOINCREMENT,site_id INTEGER REFERENCES websites(id) ON DELETE CASCADE,created_at DATETIME,status TEXT);
 CREATE TABLE ai_messages(id INTEGER PRIMARY KEY,session_id INTEGER REFERENCES ai_sessions(id) ON DELETE CASCADE);
 CREATE TABLE log_analysis_jobs(id INTEGER PRIMARY KEY AUTOINCREMENT,site_id INTEGER REFERENCES websites(id) ON DELETE CASCADE,created_at DATETIME,status TEXT,updated_at DATETIME);
 INSERT INTO websites VALUES(51,'one.example','full',14);
 INSERT INTO proxy_sites VALUES ('p');
 INSERT INTO proxy_names VALUES ('p','primary','two.example');
 INSERT INTO ai_sessions VALUES (99,51,NULL,'completed');
 INSERT INTO ai_messages VALUES(45,99);
 INSERT INTO log_analysis_jobs(id,site_id) VALUES(501,51);
 DELETE FROM log_analysis_jobs;`)
	for i := 0; i < 2; i++ {
		for _, q := range logScopeSchema {
			exec(q)
		}
		if err := upgradeLogScopes(); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO log_analysis_jobs(site_id) SELECT id FROM diagnostic_domains WHERE domain='two.example';
 INSERT INTO ai_sessions(site_id) SELECT id FROM diagnostic_domains WHERE id<0`)
	check := func(q string, n int) {
		t.Helper()
		var got int
		if e := DB.QueryRow(q).Scan(&got); e != nil || got != n {
			t.Fatalf("%s got %d, want %d, error %v", q, got, n, e)
		}
	}
	check("select id from log_analysis_jobs where site_id<0", 502)
	check("select count(*) from websites where access_log_mode='full' and log_retention_days=14 and nginx_error_log=-1", 1)
	check("select count(*) from pragma_foreign_key_check", 0)
	exec("DELETE FROM proxy_sites")
	check("select count(*) from log_analysis_jobs", 0)
	check("select count(*) from ai_sessions where id=99", 1)
	check("select count(*) from ai_messages where session_id=99", 1)
	exec("DELETE FROM websites")
	check("select count(*) from ai_messages", 0)
}

func TestLogScopeUpgradeChecksOnlyAffectedRelationships(t *testing.T) {
	openTempDB(t)
	if err := RunMigrations(); err != nil {
		t.Fatal(err)
	}
	DB.SetMaxOpenConns(1)
	exec := func(q string) {
		t.Helper()
		if _, err := DB.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	exec(`PRAGMA foreign_keys=OFF;
	INSERT INTO file_backups(site_id,filename) VALUES(999,'legacy');
	PRAGMA foreign_keys=ON;`)
	if err := upgradeLogScopes(); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := DB.QueryRow("SELECT count(*) FROM file_backups WHERE site_id=999").Scan(&n); err != nil || n != 1 {
		t.Fatalf("legacy backup: count=%d err=%v", n, err)
	}
	exec(`PRAGMA foreign_keys=OFF;
	INSERT INTO ai_sessions(site_id) VALUES(999);
	PRAGMA foreign_keys=ON;`)
	if err := upgradeLogScopes(); err == nil || err.Error() != "foreign key check failed for ai_sessions" {
		t.Fatalf("bad session: %v", err)
	}
	if err := DB.QueryRow("PRAGMA foreign_keys").Scan(&n); err != nil || n != 1 {
		t.Fatalf("foreign keys: %d err=%v", n, err)
	}
}
