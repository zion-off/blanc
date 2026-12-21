package sqlite

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

func openForTest(t *testing.T) *Store {
	t.Helper()
	st, err := Open(context.Background(), filepath.Join(t.TempDir(), "blanc.db"), domain.BuiltinStatuses(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

// tiedList makes a list of three items whose first two share a rank, as
// only data written by an older blanc or by hand can have.
func tiedList(t *testing.T, st *Store) []domain.Item {
	t.Helper()
	ctx := context.Background()
	list, err := domain.NewList("Work", "", domain.UserAuthor, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Lists().Create(ctx, &list); err != nil {
		t.Fatal(err)
	}
	drafts := make([]domain.Item, 3)
	for i := range drafts {
		if drafts[i], err = domain.NewItem(list.ID, domain.ItemDraft{Title: "task"}, domain.UserAuthor, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	written, err := st.Items().Create(ctx, list.ID, domain.PlaceBottom(), drafts)
	if err != nil {
		t.Fatal(err)
	}
	items := written.Items
	if _, err := st.db.Exec("UPDATE items SET rank = (SELECT rank FROM items WHERE id = ?) WHERE id = ?", items[0].ID, items[1].ID); err != nil {
		t.Fatal(err)
	}
	return items
}

func TestALaterEntryMayEditAnItemAnEarlierEntryRespaced(t *testing.T) {
	ctx := context.Background()
	st := openForTest(t)
	items := tiedList(t, st)
	tied, moved := items[1], items[2]
	after := domain.PlaceAfter(items[0].ID)
	now := time.Now()
	moved.UpdatedAt = now
	renamed := tied
	renamed.Title, renamed.UpdatedAt = "renamed", now

	written, err := st.Items().Update(ctx, []domain.ItemUpdate{
		{Item: moved, ReadAt: items[2].UpdatedAt, Placement: &after},
		{Item: renamed, ReadAt: tied.UpdatedAt},
	})
	if err != nil {
		t.Fatalf("update = %v; the respace by the first entry is not a concurrent change", err)
	}
	if len(written.Respaced) == 0 {
		t.Fatal("placing inside the tie respaced nothing; the test needs a respace")
	}
	got, err := st.Items().Get(ctx, []int64{tied.ID})
	if err != nil || len(got) != 1 {
		t.Fatalf("get = %+v, %v", got, err)
	}
	if got[0].Title != "renamed" || !reflect.DeepEqual(written.Items[1], got[0]) {
		t.Errorf("stored %+v, reported %+v; want the renamed record in both", got[0], written.Items[1])
	}
}
