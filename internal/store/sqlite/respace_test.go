package sqlite

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"reflect"
	"strconv"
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
	drafts := make([]domain.ItemInput, 3)
	for i := range drafts {
		it, err := domain.NewItem(list.ID, domain.ItemDraft{Title: "task"}, domain.UserAuthor, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		drafts[i] = it.Input()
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

func TestAnEditAfterARespaceInOneBatchNeverMovesUpdatedAtBack(t *testing.T) {
	ctx := context.Background()
	st := openForTest(t)
	items := tiedList(t, st)
	tied, moved := items[1], items[2]
	sub, err := st.Changes().Subscribe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Close()
	sub.Watch(domain.ChangeScope{AllLists: true})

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
		t.Fatal(err)
	}

	sentinel, err := domain.NewList("Sentinel", "", domain.UserAuthor, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Lists().Create(ctx, &sentinel); err != nil {
		t.Fatal(err)
	}

	var respacedAt time.Time
	last := map[string]domain.Item{}
	for done := false; !done; {
		select {
		case c := <-sub.Changes():
			switch {
			case c.Entity == domain.EntityList:
				done = true
			case c.Item.ID == tied.ID && c.Item.Title == tied.Title:
				respacedAt = c.Item.UpdatedAt
				fallthrough
			default:
				last[c.Ref] = *c.Item
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("changes so far %+v; want every change of the batch and then the sentinel list", last)
		}
	}
	if respacedAt.IsZero() {
		t.Fatalf("no respace of item %d; the test needs one", tied.ID)
	}
	final := written.Items[1]
	if !final.UpdatedAt.After(respacedAt) {
		t.Errorf("updated_at after the edit = %v, want later than the respaced %v", final.UpdatedAt, respacedAt)
	}
	if got := last[strconv.FormatInt(tied.ID, 10)]; !reflect.DeepEqual(got, final) {
		t.Errorf("last change of item %d carries %+v, want the edit %+v", tied.ID, got, final)
	}
}
