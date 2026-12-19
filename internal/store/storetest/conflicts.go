package storetest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

func listReadAt(t *testing.T, st app.Store, id int64) time.Time {
	t.Helper()
	l, err := st.Lists().Get(context.Background(), id)
	if err != nil {
		t.Fatalf("get list %d: %v", id, err)
	}
	return l.UpdatedAt
}

func itemReadAt(t *testing.T, st app.Store, id int64) time.Time {
	t.Helper()
	it, err := st.Items().Get(context.Background(), id)
	if err != nil {
		t.Fatalf("get item %d: %v", id, err)
	}
	return it.UpdatedAt
}

func testConflicts(t *testing.T, connect Connect) {
	ctx := context.Background()
	first, second := connect(t), connect(t)
	t.Cleanup(func() { first.Close(); second.Close() })

	list := newList(t, first, "Work")
	stale := list.UpdatedAt
	renamed, assignee := "Office", "sam"
	theirs := list
	theirs.Apply(domain.ListPatch{Name: &renamed}, domain.UserAuthor, epoch.Add(time.Minute))
	if err := second.Lists().Update(ctx, theirs, stale); err != nil {
		t.Fatalf("list update with the read updated_at: %v", err)
	}
	ours := list
	ours.Apply(domain.ListPatch{Assignee: &assignee}, domain.UserAuthor, epoch.Add(time.Minute))
	if err := first.Lists().Update(ctx, ours, stale); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("list update with a stale updated_at: got %v, want ErrConflict", err)
	}
	if got, err := first.Lists().Get(ctx, list.ID); err != nil || got.Name != renamed || got.Assignee != "" || !got.UpdatedAt.Equal(theirs.UpdatedAt) {
		t.Errorf("a rejected list update must change nothing: %+v, %v", got, err)
	}
	ghost := list
	ghost.ID = 9999
	if err := first.Lists().Update(ctx, ghost, stale); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("update of a missing list: got %v, want ErrNotFound", err)
	}

	item := newItem(t, first, list.ID, "task", domain.StatusTodo, "a0")
	stale = item.UpdatedAt
	done, title := domain.StatusDone, "renamed task"
	theirItem := item
	theirItem.Apply(domain.ItemPatch{Status: &done}, domain.UserAuthor, epoch.Add(time.Minute))
	if err := second.Items().Update(ctx, theirItem, stale); err != nil {
		t.Fatalf("item update with the read updated_at: %v", err)
	}
	ourItem := item
	ourItem.Apply(domain.ItemPatch{Title: &title}, domain.UserAuthor, epoch.Add(time.Minute))
	if err := first.Items().Update(ctx, ourItem, stale); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("item update with a stale updated_at: got %v, want ErrConflict", err)
	}
	if got, err := first.Items().Get(ctx, item.ID); err != nil || got.Status != done || got.Title != "task" || !got.UpdatedAt.Equal(theirItem.UpdatedAt) {
		t.Errorf("a rejected item update must change nothing: %+v, %v", got, err)
	}
	fresh, err := first.Items().Get(ctx, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	readAt := fresh.UpdatedAt
	fresh.Apply(domain.ItemPatch{Title: &title}, domain.UserAuthor, epoch.Add(time.Minute))
	if err := first.Items().Update(ctx, fresh, readAt); err != nil {
		t.Errorf("item update after re-reading: %v", err)
	}
	if got, err := second.Items().Get(ctx, item.ID); err != nil || got.Title != title || got.Status != done {
		t.Errorf("item after re-read update = %+v, %v; want both changes", got, err)
	}
	if err := second.Items().Delete(ctx, item.ID); err != nil {
		t.Fatal(err)
	}
	if err := first.Items().Update(ctx, fresh, fresh.UpdatedAt); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("update of a deleted item: got %v, want ErrNotFound", err)
	}
}
