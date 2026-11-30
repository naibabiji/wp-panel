package executor

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/naibabiji/wp-panel/database"
)

const grubFailureFixture = "Setting up grub-pc ...\n/dev/vda does not exist, so cannot grub-install to it!\ndpkg: error processing package grub-pc (--configure):\n"

func TestMaintenanceInstallationFailureReportedOnce(t *testing.T) {
	f, monitor, _, webhook := maintenanceAlertFixture(t)
	db := database.GetDB()
	setSecuritySetting("alert_notification_mode", "actionable")
	code, pkg := classifySystemUpdateFailure("upgrade", grubFailureFixture)
	if code != "installation_grub" || pkg != "grub-pc" {
		t.Fatalf("unexpected failure: %s %s", code, pkg)
	}
	for range 2 {
		round, err := createMaintenanceRound(db, nil, true, true)
		if err != nil {
			t.Fatal(err)
		}
		status := SystemPackageUpdateStatus{MaintenanceRoundID: round.ID, Stage: "upgrade", Status: "failed", FailureCode: code, FailurePackage: pkg}
		if err := finishMaintenanceInstallRound(db, round, status); err != nil {
			t.Fatal(err)
		}
		var gotStatus, gotCode string
		if err := db.QueryRow(`SELECT status,message_code FROM system_maintenance_actions WHERE id=?`, round.ID).Scan(&gotStatus, &gotCode); err != nil || gotStatus != "failed" || gotCode != code {
			t.Fatalf("unexpected round terminal state: %s %s %v", gotStatus, gotCode, err)
		}
		if err := monitor.run(context.Background(), db); err != nil {
			t.Fatal(err)
		}
		f.now = f.now.AddDate(0, 0, 1)
	}
	if len(*webhook) != 1 || !strings.Contains((*webhook)[0], "grub-pc") || !strings.Contains((*webhook)[0], "备份") {
		t.Fatalf("unexpected notifications: %v", *webhook)
	}
}

func TestMaintenanceTemporaryAPTFailureNeedsThreeConsecutiveDays(t *testing.T) {
	f, monitor, _, webhook := maintenanceAlertFixture(t)
	db := database.GetDB()
	for _, step := range []struct{ days, want int }{{0, 0}, {0, 0}, {2, 0}, {1, 0}, {1, 1}, {1, 1}} {
		f.now = f.now.AddDate(0, 0, step.days)
		if err := recordPackageMaintenanceFailure(db, "installation_sources", "", f.now); err != nil {
			t.Fatal(err)
		}
		if err := monitor.run(context.Background(), db); err != nil {
			t.Fatal(err)
		}
		if len(*webhook) != step.want {
			t.Fatalf("%v notifications: %v, want %d", f.now, *webhook, step.want)
		}
	}
}

func TestMaintenanceGRUBPendingPausesAutomaticReboot(t *testing.T) {
	cfg, f := setupMaintenanceRunner(t)
	old := systemUpdateGRUBPending
	t.Cleanup(func() { systemUpdateGRUBPending = old })
	pending := true
	systemUpdateGRUBPending = func(context.Context) (bool, error) { return pending, nil }
	systemPackageRunningKernelOld := systemPackageRunningKernel
	systemPackageKernelGreaterOld := systemPackageKernelGreater
	t.Cleanup(func() {
		systemPackageRunningKernel, systemPackageKernelGreater = systemPackageRunningKernelOld, systemPackageKernelGreaterOld
	})
	systemPackageRunningKernel = func() (string, error) { return "old", nil }
	systemPackageKernelGreater = func(string, string) (bool, error) { return true, nil }
	target := maintenanceTarget{Kind: "reboot", Target: "kernel/new"}
	round := maintenanceFixtureRound(t, target, true)
	ctx := context.Background()
	if safeToRetry, err := executeMaintenanceTarget(ctx, cfg, &round, target, nil, false); err != nil || !safeToRetry {
		t.Fatalf("bootloader problem must defer the restart: %v %v", safeToRetry, err)
	}
	if strings.Contains(strings.Join(f.commands, "\n"), "systemctl reboot") {
		t.Fatal("automatic reboot ran with an unconfigured bootloader package")
	}
	pending = false
	_, _ = executeMaintenanceTarget(ctx, cfg, &round, target, nil, false)
	if !strings.Contains(strings.Join(f.commands, "\n"), "systemctl reboot") {
		t.Fatalf("a confirmed repaired package status should release the pause: %v", f.commands)
	}
}

func TestSystemUpdateDiagnosticRetainsEvidenceAndRedactsSecrets(t *testing.T) {
	log := "Err https://username:private@mirror.example.test/path?token=PRIVATE\nAuthorization: Bearer SECRETVALUE\n" +
		"Could not resolve 'mirror.internal' [IP: 192.0.2.1 443]\nCould not connect to mirror.example:443 (198.51.100.2).\nrepo_password=multi word PIN\n" + grubFailureFixture
	got, err := SystemUpdateDiagnostic(strings.NewReader(log))
	if err != nil || !strings.Contains(got, "/dev/vda does not exist") {
		t.Fatalf("missing APT error: %v %s", err, got)
	}
	for _, fragment := range []string{"username", "private", "mirror.example.test", "PRIVATE", "SECRETVALUE", "mirror.internal", "192.0.2.1", "198.51.100.2", "mirror.example", "multi word PIN"} {
		if strings.Contains(got, fragment) {
			t.Errorf("diagnostic leaked %q: %s", fragment, got)
		}
	}
}

func TestSystemUpdateTranscriptPreservesEndWhenTrimmed(t *testing.T) {
	dir := t.TempDir()
	id := "1796011587262507911"
	log, err := openSystemUpdateLog(dir, id)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = log.Write([]byte(strings.Repeat("a", systemUpdateLogLimit) + "\n" + grubFailureFixture))
	log.close()
	cfg, _ := setupMaintenanceRunner(t)
	cfg.Panel.DataDir = dir
	f, err := OpenSystemUpdateLog(cfg, id)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Mode().Perm() != 0600 || info.Size() > systemUpdateLogLimit {
		t.Fatalf("unexpected log metadata: %v %v", info, err)
	}
	got, err := SystemUpdateDiagnostic(f)
	if err != nil || !strings.Contains(got, "/dev/vda does not exist") {
		t.Fatalf("truncation lost the error: %v", err)
	}
}

func TestMaintenanceRunnerPreservesActualAPTOutcomeAndTranscript(t *testing.T) {
	for _, tc := range []struct {
		name, output, wantCode, wantStatus string
		err                                error
	}{
		{"grub", grubFailureFixture, "installation_grub", "failed", errors.New("exit status 100")},
		{"download", "E: Failed to fetch https://mirror.example.test/pool/pkg.deb", "installation_download", "failed", errors.New("exit status 100")},
		{"interrupted", "", "installation_interrupted", "unknown", context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, _ := setupMaintenanceRunner(t)
			db := database.GetDB()
			round, err := createMaintenanceRound(db, nil, true, true)
			if err != nil {
				t.Fatal(err)
			}
			const id = "1796011587262507911"
			planPath := filepath.Join(cfg.Panel.DataDir, "plan.json")
			plan := systemPackageUpdatePlan{ID: id, PlanPath: planPath, StatusPath: SystemPackageUpdateStatusPath(cfg), MaintenanceRoundID: round.ID, MaintenanceDBPath: cfg.SQLite.Path}
			if err := writePanelDBRestoreJSON(planPath, plan); err != nil {
				t.Fatal(err)
			}
			oldCommand, oldPreflight := systemPackageUpdateCommand, systemPackageUpdatePreflight
			t.Cleanup(func() { systemPackageUpdateCommand, systemPackageUpdatePreflight = oldCommand, oldPreflight })
			systemPackageUpdatePreflight = func(context.Context) (string, error) {
				return "0 upgraded, 0 newly installed, 0 to remove and 0 not upgraded.\n", nil
			}
			systemPackageUpdateCommand = func(ctx context.Context, name string, _ ...string) error {
				if name == "env" {
					_, _ = systemUpdateLogFromContext(ctx).Write([]byte(tc.output))
					return tc.err
				}
				return nil
			}
			if err := RunSystemPackageUpdatePlan(planPath); err == nil {
				t.Fatal("package runner reported success")
			}
			receipt := ReadSystemPackageUpdateStatus(cfg)
			if receipt.FailureCode != tc.wantCode || receipt.MaintenanceRoundID != round.ID {
				t.Fatalf("unexpected receipt: %+v", receipt)
			}
			var gotStatus string
			if err := db.QueryRow(`SELECT status FROM system_maintenance_actions WHERE id=?`, round.ID).Scan(&gotStatus); err != nil || gotStatus != tc.wantStatus {
				t.Fatalf("unexpected round state %s: %v", gotStatus, err)
			}
			output, err := OpenSystemUpdateLog(cfg, id)
			if err != nil {
				t.Fatal(err)
			}
			defer output.Close()
			raw, err := io.ReadAll(output)
			if err != nil || !strings.Contains(string(raw), tc.output) || !strings.Contains(string(raw), "Result: failed") {
				t.Fatalf("unexpected transcript: %s; %v", raw, err)
			}
		})
	}
}

func TestLegacyAPTFailureRemainsActiveUntilNewVerification(t *testing.T) {
	roundAt := "2026-11-30T04:06:27Z"
	legacy := systemMaintenanceAction{ID: 12, Kind: "round", Phase: "install", Status: "unknown", MessageCode: "installation_interrupted", RequestedAt: roundAt}
	ids, _ := maintenanceActiveActions([]systemMaintenanceAction{legacy}, SystemPackageUpdateStatus{Status: "failed", StartedAt: roundAt})
	if len(ids) != 1 || ids[0] != legacy.ID {
		t.Fatalf("legacy failure incorrectly resolved: %v", ids)
	}
	setupMaintenanceRunner(t)
	db := database.GetDB()
	_, err := db.Exec(`INSERT INTO system_maintenance_actions(id,kind,target,phase,status,message_code,requested_at) VALUES(?,'round','legacy','install','unknown','installation_interrupted',?)`, legacy.ID, roundAt)
	if err != nil {
		t.Fatal(err)
	}
	receipt := SystemPackageUpdateStatus{Status: "success", StartedAt: "2026-11-30T05:30:00Z"}
	if err := retireLegacyMaintenanceInstallRounds(db, receipt); err != nil {
		t.Fatal(err)
	}
	actions, err := loadMaintenanceActions(db)
	if err != nil {
		t.Fatal(err)
	}
	ids, _ = maintenanceActiveActions(actions, SystemPackageUpdateStatus{Status: "running", StartedAt: "2026-12-01T05:30:00Z"})
	if len(ids) != 0 {
		t.Fatalf("a later task reactivated a resolved legacy round: %v", ids)
	}
}
