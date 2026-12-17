package executor

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func TestSiteMigrationFailureNoticeSurvivesCleanup(t *testing.T) {
	for _, tc := range []struct{ remote, expected string }{{"wp_url", "wp_url"}, {"untrusted raw error", "target"}, {"", "source_database"}} {
		t.Run(tc.expected, func(t *testing.T) {
			store, _ := newSiteMigrationStoreTest(t)
			c := &SiteMigrationControlService{db: store.db}
			ctx := context.Background()
			const id = "migration_0000001"
			if tc.remote != "" {
				if err := c.DeleteSourceTask(ctx, id, tc.remote); err != nil {
					t.Fatal(err)
				}
			} else {
				p := siteMigrationStageProcessor{cleanup: c}
				if err := p.HandleFailure(ctx, &siteMigrationSite{ID: id}, &migrationFailure{"source_database", errors.New("private")}); err != nil {
					t.Fatal(err)
				}
			}
			var count int
			if err := store.db.QueryRow("SELECT COUNT(*) FROM site_migration_sites WHERE id=?", id).Scan(&count); err != nil || count != 0 {
				t.Fatalf("task count %d, %v", count, err)
			}
			notices := (&SiteMigrationControlService{db: store.db}).FailureNotices()
			if len(notices) != 1 || notices[0] != (SiteMigrationNotice{"example.com", tc.expected, true}) {
				t.Fatalf("notices=%+v", notices)
			}
			c.BeginNoticeBatch("batch_next")
			if len(c.FailureNotices()) != 0 {
				t.Fatal("stale notice")
			}
		})
	}
}

func TestSiteMigrationFailureReason(t *testing.T) {
	scope := siteMigrationTaskCleanupScope{Direction: "target", Stage: "configuring_target"}
	for code, cause := range map[string]error{
		"parent_root":   fmt.Errorf("wrapped: %w", &migrationFailure{"parent_root", errors.New("private")}),
		"communication": ErrSiteMigrationPairRejected,
		"target":        errors.New("secret"),
	} {
		if got := migrationFailureCode(scope, cause); got != code {
			t.Errorf("got %q want %q", got, code)
		}
	}
}
