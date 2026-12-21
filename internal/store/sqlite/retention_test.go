package sqlite_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

func countListChanges(t *testing.T, db *sql.DB) int {
	t.Helper()
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM changes WHERE entity = 'list'").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestTheUpgradeGivesExistingListsTheirRetentionTimesWithoutChanges(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "blanc.db")
	openVersion6Database(t, path)
	db := openRaw(t, path)
	applyScript(t, db, "007_change_records.sql", 7)
	mustExec(t, db, "UPDATE lists SET archived = 1, updated_at = 3000 WHERE id = 2")
	before := countListChanges(t, db)
	db.Close()

	st := openStore(t, path)
	lists, err := st.Lists().All(ctx)
	if err != nil || len(lists) != 2 {
		t.Fatalf("lists after the upgrade = %+v, %v", lists, err)
	}
	work, home := lists[0], lists[1]
	if !work.AutoArchive || !work.AutoDelete || !work.ArchivedAt.IsZero() || !work.ActivityAt.Equal(time.UnixMicro(0).UTC()) {
		t.Errorf("Work after the upgrade = %+v, want both switches on, no archived_at and activity_at at its updated_at", work)
	}
	if !home.AutoArchive || !home.AutoDelete || home.ArchivedAt.IsZero() || !home.ActivityAt.Equal(time.UnixMicro(3000).UTC()) {
		t.Errorf("Home after the upgrade = %+v, want an archived_at and activity_at at its updated_at", home)
	}
	st.Close()

	db = openRaw(t, path)
	defer db.Close()
	if after := countListChanges(t, db); after != before {
		t.Errorf("the upgrade wrote %d list changes, want none", after-before)
	}
}

// TestTheUpgradeStartsTheDeleteClockOfArchivedListsAtTheUpgrade checks
// that a list archived long before the upgrade gets the upgrade's time as
// archived_at, so the first sweep with the default cut-off keeps it.
func TestTheUpgradeStartsTheDeleteClockOfArchivedListsAtTheUpgrade(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "blanc.db")
	openVersion6Database(t, path)
	db := openRaw(t, path)
	applyScript(t, db, "007_change_records.sql", 7)
	mustExec(t, db, "UPDATE lists SET archived = 1, updated_at = 3000 WHERE id = 2")
	db.Close()

	before := time.Now().Truncate(time.Millisecond)
	st := openStore(t, path)
	after := time.Now()
	home, err := st.Lists().Get(ctx, 2)
	if err != nil || home.ArchivedAt.Before(before) || home.ArchivedAt.After(after) {
		t.Fatalf("Home after the upgrade = %+v, %v; want archived_at between %v and %v", home, err, before, after)
	}
	now := time.Now()
	swept, err := st.Retention().Sweep(ctx, domain.Sweep{Now: now, By: domain.UserAuthor, DeleteArchivedBefore: now.AddDate(0, 0, -30)})
	if err != nil || len(swept.Deleted) != 0 {
		t.Errorf("first sweep after the upgrade deleted %+v, %v; want the list archived before the upgrade kept", swept.Deleted, err)
	}
}

func TestTheUpgradeTakesActivityFromTheItemsOfAList(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "blanc.db")
	openVersion6Database(t, path)
	st := openStore(t, path)
	home, err := st.Lists().Get(ctx, 2)
	if err != nil || !home.ActivityAt.Equal(time.UnixMicro(2000).UTC()) {
		t.Errorf("Home after the upgrade = %+v, %v; want activity_at at the updated_at of its item", home, err)
	}
}

func TestDeletingAnItemCountsAsActivityAtTheStoreClock(t *testing.T) {
	ctx := context.Background()
	st := openStore(t, filepath.Join(t.TempDir(), "blanc.db"))
	list := createList(t, st, "Work")
	it := createItem(t, st, list.ID, domain.ItemDraft{Title: "task"})
	before := time.Now().Truncate(time.Millisecond)
	if err := st.Items().Delete(ctx, []int64{it.ID}); err != nil {
		t.Fatal(err)
	}
	after := time.Now()
	got, err := st.Lists().Get(ctx, list.ID)
	if err != nil || got.ActivityAt.Before(before) || got.ActivityAt.After(after) {
		t.Errorf("activity_at after the delete = %v, %v; want between %v and %v", got.ActivityAt, err, before, after)
	}
}
