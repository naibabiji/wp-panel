package executor

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/naibabiji/wp-panel/config"
	"github.com/naibabiji/wp-panel/database"
)

func TestWatchdogRestoresOnlyCompatibleSnapshot(t *testing.T) {
	dir := t.TempDir()
	cfg := &config.Config{}
	cfg.SQLite.Path = filepath.Join(dir, "live.db")
	if err := database.Open(cfg.SQLite.Path); err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if err := database.RunMigrations(); err != nil {
		t.Fatal(err)
	}
	if err := database.RunUpgrades(); err != nil {
		t.Fatal(err)
	}
	backup, err := database.BackupDatabase(filepath.Join(dir, "before"))
	if err != nil {
		t.Fatal(err)
	}
	if shouldRestoreDBAfterHealthFailure(backup) {
		t.Fatal("healthy unchanged schema should preserve writes")
	}
	if _, err := database.GetDB().Exec("INSERT INTO schema_version(version) VALUES ('future')"); err != nil {
		t.Fatal(err)
	}
	if !shouldRestoreDBAfterHealthFailure(backup) {
		t.Fatal("readable future schema must roll back")
	}
	wrong, err := database.BackupDatabase(filepath.Join(dir, "after"))
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{wrong, filepath.Join(dir, "missing")} {
		if err := restoreDBFile(cfg, bad); err == nil {
			t.Fatal("accepted invalid snapshot")
		}
		if v, err := database.DBBackupSchemaVersion(cfg.SQLite.Path); err != nil || v != "future" {
			t.Fatalf("changed live DB: %s %v", v, err)
		}
	}
	cfg.Panel.DataDir = dir
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true,"version":"v1.17.1"}`))
	}))
	defer server.Close()
	plan := rollbackPlan{CurrentVersion: "v1.17.1", TargetVersion: "v1.17.2", Trigger: "manual",
		BackupBinary: filepath.Join(dir, "binary.bak"), BackupDB: wrong, HealthURL: server.URL}
	target := filepath.Join(dir, "binary")
	path := filepath.Join(dir, "plan.json")
	for _, file := range []string{plan.BackupBinary, path} {
		if err := os.WriteFile(file, []byte("old"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var actions []string
	service := func(action string) error {
		actions = append(actions, action)
		if action == "restart" && shouldRestoreDBAfterHealthFailure(backup) {
			t.Fatal("restart with incompatible DB")
		}
		return nil
	}
	rollbackPanelUpdate(cfg, plan, path, "test", target, service)
	if _, err := os.Stat(path); err != nil || strings.Join(actions, ",") != "stop" {
		t.Fatalf("failed rollback: %v %v", actions, err)
	}
	plan.BackupDB = backup
	plan.CreatedAt = "retry"
	rollbackPanelUpdate(cfg, plan, path, "test", target, service)
	if _, err := os.Stat(path); !os.IsNotExist(err) || strings.Join(actions, ",") != "stop,stop,restart" {
		t.Fatalf("rollback: %v %v", actions, err)
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != "old" {
		t.Fatalf("binary: %s %v", data, err)
	}
}
