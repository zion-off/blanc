package sqlite_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/zion-off/blanc/internal/domain"
)

func TestIDsOfDeletedRecordsAreNeverGivenOut(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "blanc.db")
	st := openStore(t, path)
	keep := createList(t, st, "Keep")
	gone := createList(t, st, "Gone")
	item := createItem(t, st, keep.ID, domain.ItemDraft{Title: "gone"})
	if err := st.Items().Delete(ctx, []int64{item.ID}); err != nil {
		t.Fatal(err)
	}
	if err := st.Lists().Delete(ctx, gone.ID); err != nil {
		t.Fatal(err)
	}
	st.Close()

	reopened := openStore(t, path)
	if list := createList(t, reopened, "New"); list.ID <= gone.ID {
		t.Errorf("new list got id %d, want one above the deleted list's %d", list.ID, gone.ID)
	}
	if next := createItem(t, reopened, keep.ID, domain.ItemDraft{Title: "new"}); next.ID <= item.ID {
		t.Errorf("new item got id %d, want one above the deleted item's %d", next.ID, item.ID)
	}
}
