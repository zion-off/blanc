package sqlite

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

func TestConcurrentWritersPickDistinctRanks(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "blanc.db")
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	var stores [2]*Store
	for i := range stores {
		st, err := Open(ctx, path, domain.BuiltinStatuses(), log)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { st.Close() })
		stores[i] = st
	}
	list, err := domain.NewList("Work", "", domain.UserAuthor, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := stores[0].Lists().Create(ctx, &list); err != nil {
		t.Fatal(err)
	}
	const perWriter = 15
	errs := make(chan error, len(stores)*perWriter)
	for _, st := range stores {
		go func() {
			for range perWriter {
				it, _ := domain.NewItem(list.ID, domain.ItemDraft{Title: "task"}, domain.UserAuthor, time.Now())
				_, err := st.Items().Create(ctx, list.ID, domain.PlaceTop(), []domain.ItemInput{it.Input()})
				errs <- err
			}
		}()
	}
	for range len(stores) * perWriter {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	lists, err := stores[1].Items().ByLists(ctx, domain.ListsOf(list.ID), domain.ItemFilter{})
	if err != nil {
		t.Fatal(err)
	}
	ranks := map[string]bool{}
	for _, it := range lists[0].Items {
		if ranks[it.Rank] {
			t.Errorf("two items share rank %q", it.Rank)
		}
		ranks[it.Rank] = true
	}
	if len(lists[0].Items) != len(stores)*perWriter {
		t.Errorf("%d items, want %d", len(lists[0].Items), len(stores)*perWriter)
	}
}
