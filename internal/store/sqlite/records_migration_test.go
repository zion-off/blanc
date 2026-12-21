package sqlite_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

// openVersion6Database makes a database as blanc 0.9.0 left it: schema
// version 6, the lists Work and Home, and an item that was moved from Work
// to Home under the trigger that wrote a move as two rows without records.
func openVersion6Database(t *testing.T, path string) {
	t.Helper()
	db := openBaseDatabase(t, path)
	insertLists(t, db, "Work", "Home")
	applyScript(t, db, "004_list_name_folds.sql", 4)
	mustExec(t, db, "UPDATE lists SET name_fold = lower(name)")
	applyScript(t, db, "005_list_name_folds_unique.sql", 5)
	applyScript(t, db, "006_authorship_metadata.sql", 6)
	mustExec(t, db, `INSERT INTO items (list_id, title, notes, status, assignee, rank, meta, created_at, updated_at)
VALUES (1, 'task', 'say "hi" to ü', 'todo', 'ana', 'a0', '{"source":"import"}', 1000, 1000)`)
	mustExec(t, db, "UPDATE items SET list_id = 2, updated_at = 2000 WHERE id = 1")
	db.Close()
}

func applyScript(t *testing.T, db *sql.DB, name string, version int) {
	t.Helper()
	script, err := os.ReadFile(filepath.Join("migrations", name))
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, string(script))
	mustExec(t, db, fmt.Sprintf("PRAGMA user_version = %d", version))
}

func mustExec(t *testing.T, db *sql.DB, query string) {
	t.Helper()
	if _, err := db.Exec(query); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

func nextChange(t *testing.T, sub app.Subscription) domain.Change {
	t.Helper()
	select {
	case c, ok := <-sub.Changes():
		if !ok {
			t.Fatal("feed closed")
		}
		return c
	case <-time.After(10 * time.Second):
		t.Fatal("no change delivered")
	}
	return domain.Change{}
}

func TestAMoveAfterTheUpgradeFromVersion6IsOneChangeWithTheStoredRecord(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "blanc.db")
	openVersion6Database(t, path)
	st := openStore(t, path)
	sub, err := st.Changes().Subscribe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Close()
	sub.Watch(domain.ChangeScope{ListIDs: []int64{1, 2}})

	items, err := st.Items().Get(ctx, []int64{1})
	if err != nil || len(items) != 1 {
		t.Fatalf("item after the upgrade = %+v, %v", items, err)
	}
	moved := items[0]
	moved.ListID, moved.UpdatedAt = 1, epoch
	written, err := st.Items().Update(ctx, []domain.ItemUpdate{{Item: moved, ReadAt: items[0].UpdatedAt}})
	if err != nil {
		t.Fatal(err)
	}
	createList(t, st, "Sentinel")

	change := nextChange(t, sub)
	if change.Entity != domain.EntityItem || change.Op != domain.OpUpdated || change.ListID != 1 || change.PreviousListID != 2 {
		t.Fatalf("change = %+v, want the item updated in list 1 with previous_list_id 2", change)
	}
	if change.Item == nil || !reflect.DeepEqual(*change.Item, written.Items[0]) {
		t.Errorf("record = %+v, want the stored item %+v", change.Item, written.Items[0])
	}
	if next := nextChange(t, sub); next.Entity != domain.EntityList {
		t.Errorf("change after the move = %+v, want the sentinel list: a move is one change", next)
	}
}
