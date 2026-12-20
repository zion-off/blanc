package sqlite_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/domain"
)

func TestMigrationAttributesExistingRecordsToTheUser(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "blanc.db")
	db := openBaseDatabase(t, path)
	insertLists(t, db, "Work")
	if _, err := db.Exec("INSERT INTO items (list_id, title, status, rank, created_at, updated_at) VALUES (1, 'task', 'todo', 'a0', 0, 0)"); err != nil {
		t.Fatal(err)
	}
	db.Close()

	st := openStore(t, path)
	list, err := st.Lists().Get(ctx, 1)
	if err != nil || list.CreatedBy != domain.UserAuthor || list.UpdatedBy != domain.UserAuthor || list.Meta == nil || len(list.Meta) != 0 {
		t.Errorf("list after migration = %+v, %v", list, err)
	}
	items, err := st.Items().Get(ctx, []int64{1})
	if err != nil || len(items) != 1 {
		t.Fatalf("items after migration = %+v, %v", items, err)
	}
	if item := items[0]; item.CreatedBy != domain.UserAuthor || item.UpdatedBy != domain.UserAuthor || item.Meta == nil || len(item.Meta) != 0 {
		t.Errorf("item after migration = %+v", item)
	}
}

func TestStoredAuthorThatIsNotValidIsAnError(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "blanc.db")
	st := openStore(t, path)
	list := createList(t, st, "Work")
	if _, err := openRaw(t, path).Exec("UPDATE lists SET created_by = ? WHERE id = ?", "two\nlines", list.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Lists().Get(ctx, list.ID); err == nil || !strings.Contains(err.Error(), "created_by") {
		t.Errorf("Get = %v, want an error naming created_by", err)
	}
	if _, err := st.Lists().Summaries(ctx); err == nil {
		t.Error("Summaries must fail on an invalid stored author too")
	}
}
