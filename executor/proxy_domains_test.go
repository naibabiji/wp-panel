package executor

import (
	"context"
	"github.com/naibabiji/wp-panel/database"
	"testing"
	"time"
)

func TestProxyDomainsIsolation(t *testing.T) {
	setupSiteProvisioningConflictTest(t)
	ctx := context.Background()
	db := database.GetDB()
	legacy := insertRegenTestWebsite(t, "blog.example.com", "existing.conf", "paused")
	if _, err := db.Exec("UPDATE websites SET aliases='Shop.Example.com' WHERE id=?", legacy); err != nil {
		t.Fatal(err)
	}
	for _, conflict := range []string{"SHOP.example.com", "blog.example.com"} {
		if _, err := reserveProxySite(ctx, proxyDomains{"new.example.com", []string{conflict}}, "{}"); SiteProvisioningErrorCode(err) != "domain_conflict" {
			t.Fatalf("missing conflict %s %v", conflict, err)
		}
	}
	id, err := reserveProxySite(ctx, proxyDomains{"Music.example.com", []string{"www.music.example.com", "www.music.example.com"}}, "{}")
	if err != nil {
		t.Fatal(err)
	}
	if !TryAcquireSiteOpLock(legacy, "test") {
		t.Fatal("legacy lock")
	}
	defer ReleaseSiteOpLock(legacy)
	f, err := lockProxySite(id)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := lockProxySite(id); err == nil {
		t.Fatal("duplicate proxy lock")
	}
	if _, err := lockProxySite("1"); err == nil {
		t.Fatal("integer lock accepted")
	}
	for _, name := range []string{"music.example.com", "www.music.example.com"} {
		if err := checkPortableDomainAndMigration(ctx, "new.example.com", []string{name}); SiteProvisioningErrorCode(err) != "domain_conflict" {
			t.Fatal(err)
		}
		if _, err := db.Exec("UPDATE websites SET aliases=? WHERE id=?", "free.example.com\n"+name, legacy); err == nil {
			t.Fatal("direct write stole name")
		}
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := (proxyDomains{"new.example.com", []string{"shop.example.com"}}).replace(ctx, tx, id); SiteProvisioningErrorCode(err) != "domain_conflict" {
		t.Fatalf("rename %v", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRow("SELECT count(*) FROM proxy_names WHERE site_id=? AND name IN ('music.example.com','www.music.example.com')", id).Scan(&n); err != nil || n != 2 {
		t.Fatalf("lost names %d %v", n, err)
	}
	if _, err := db.Exec("DELETE FROM proxy_sites WHERE id=?", id); err != nil {
		t.Fatal(err)
	}
	if err := findSiteProvisioningDomainConflict(ctx, "music.example.com", nil); err != nil {
		t.Fatal(err)
	}
	if err := findSiteProvisioningDomainConflict(ctx, "blog.example.com", nil); err == nil {
		t.Fatal("deleted other site")
	}
}

func TestProxyClaimWhilePublishing(t *testing.T) {
	setupSiteProvisioningConflictTest(t)
	release, err := lockDomainNames("Example.com")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if _, err := reserveProxySite(context.Background(), proxyDomains{"a.example.com", []string{"example.com"}}, "{}"); err == nil {
		t.Fatal("claim during publish")
	}
	if _, err := reserveProxySite(context.Background(), proxyDomains{"a.example.com", nil}, "{}"); err != nil {
		t.Fatal(err)
	}
}

func TestProxyMigrationReservation(t *testing.T) {
	store, _ := newSiteMigrationStoreTest(t)
	ctx := context.Background()
	if _, err := store.db.Exec(`UPDATE site_migration_sites SET settings_snapshot='{"source_aliases":["media.example.com"]}'`); err != nil {
		t.Fatal(err)
	}
	const task = "migration_0000001"
	if err := store.acquireLock(ctx, task, nil, "target.example.com", "target", time.Now()); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"media.example.com", "target.example.com"} {
		if _, err := reserveProxySite(ctx, proxyDomains{"other.example.com", []string{name}}, "{}"); err == nil {
			t.Fatal("stole migration name", name)
		}
	}
	if err := store.releaseLock(ctx, task, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := reserveProxySite(ctx, proxyDomains{"media.example.com", nil}, "{}"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec("UPDATE site_migration_locks SET status='active'"); err == nil {
		t.Fatal("reclaimed proxy alias")
	}
	if err := store.acquireLock(ctx, task, nil, "target.example.com", "target", time.Now()); err == nil {
		t.Fatal("new migration stole proxy alias")
	}
}
