package app_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/rank"
)

func tiedList(t *testing.T, r *racer, names ...string) (domain.List, []domain.Item) {
	t.Helper()
	list, err := r.svc.Lists.Create(context.Background(), "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	items := addItems(t, r.svc, list.ID, names...)
	r.setRank(t, "a0", items...)
	return list, items
}

func TestItems_StepMovesThroughTies(t *testing.T) {
	ctx := context.Background()
	r := newRacer(t)
	list, it := tiedList(t, r, "a", "b", "c")
	if _, err := r.svc.Items.Move(ctx, it[0].ID, domain.PlaceAfter(it[1].ID)); err != nil {
		t.Fatal(err)
	}
	if got, want := titles(t, r.other, list.ID), []string{"b", "a", "c"}; !equal(got, want) {
		t.Errorf("one step down: order = %v, want %v", got, want)
	}
	if _, err := r.svc.Items.Move(ctx, it[2].ID, domain.PlaceBefore(it[0].ID)); err != nil {
		t.Fatal(err)
	}
	if got, want := titles(t, r.other, list.ID), []string{"b", "c", "a"}; !equal(got, want) {
		t.Errorf("one step up: order = %v, want %v", got, want)
	}
}

func TestItems_ConcurrentAddsGetDistinctRanks(t *testing.T) {
	ctx := context.Background()
	r := newRacer(t)
	list, err := r.svc.Lists.Create(ctx, "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	var arrived atomic.Int32
	barrier := make(chan struct{})
	r.hooks.set(func(h *hooks) {
		h.byList = func(int64) {
			if arrived.Add(1) == 2 {
				close(barrier)
			}
			select {
			case <-barrier:
			case <-time.After(300 * time.Millisecond):
			}
		}
	})
	var wg sync.WaitGroup
	added := make([]domain.Item, 2)
	for i := range added {
		wg.Add(1)
		go func() {
			defer wg.Done()
			it, err := r.svc.Items.Add(ctx, list.ID, domain.ItemDraft{Title: "task"}, domain.PlaceBottom())
			if err != nil {
				t.Error(err)
			}
			added[i] = it
		}()
	}
	wg.Wait()
	if added[0].Rank == added[1].Rank {
		t.Errorf("concurrent adds share rank %q", added[0].Rank)
	}
}

func TestItems_MoveCorruptItemBesideTie(t *testing.T) {
	cases := []struct {
		name, corrupt string
		place         func(it []domain.Item) domain.Placement
	}{
		{"after the tie's first item", "Z!", func(it []domain.Item) domain.Placement { return domain.PlaceAfter(it[0].ID) }},
		{"before the tie's last item", "a~", func(it []domain.Item) domain.Placement { return domain.PlaceBefore(it[1].ID) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			r := newRacer(t)
			list, it := tiedList(t, r, "a", "b")
			m := addItems(t, r.svc, list.ID, "m")[0]
			r.setRank(t, c.corrupt, m)
			moved, err := r.svc.Items.Move(ctx, m.ID, c.place(it))
			if err != nil {
				t.Fatalf("moving the corrupt item beside the tie: %v", err)
			}
			if _, err := rank.Between(moved.Rank, ""); err != nil {
				t.Errorf("moved item got rank %q: %v", moved.Rank, err)
			}
			if got, want := titles(t, r.other, list.ID), []string{"a", "m", "b"}; !equal(got, want) {
				t.Errorf("order = %v, want %v", got, want)
			}
		})
	}
}

func TestItems_MoveBesideTieKeepsOrderUntilTheMove(t *testing.T) {
	cases := []struct {
		name          string
		names, ranks  []string
		mover, anchor int
		after         bool
		want          []string
	}{
		{"mover inside the tie", []string{"P", "A", "B", "C", "Q"}, []string{"a0", "a01", "a01", "a01", "a1"}, 3, 2, false, []string{"P", "A", "C", "B", "Q"}},
		{"mover right above the tie", []string{"P", "m", "a", "b"}, []string{"Zx", "Zz", "a0", "a0"}, 1, 2, true, []string{"P", "a", "m", "b"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			r := newRacer(t)
			list, err := r.svc.Lists.Create(ctx, "Work", "")
			if err != nil {
				t.Fatal(err)
			}
			it := addItems(t, r.svc, list.ID, c.names...)
			for i, key := range c.ranks {
				r.setRank(t, key, it[i])
			}
			var states [][]string
			r.hooks.set(func(h *hooks) {
				h.itemWritten = func(domain.Item) { states = append(states, titles(t, r.other, list.ID)) }
			})
			at := domain.PlaceBefore(it[c.anchor].ID)
			if c.after {
				at = domain.PlaceAfter(it[c.anchor].ID)
			}
			if _, err := r.svc.Items.Move(ctx, it[c.mover].ID, at); err != nil {
				t.Fatal(err)
			}
			if len(states) < 2 {
				t.Fatalf("got %d writes, want a re-rank before the move", len(states))
			}
			for i, state := range states[:len(states)-1] {
				if !equal(state, c.names) {
					t.Errorf("order after re-rank write %d = %v, want %v", i+1, state, c.names)
				}
			}
			if got := states[len(states)-1]; !equal(got, c.want) {
				t.Errorf("order after the move = %v, want %v", got, c.want)
			}
		})
	}
}

func TestItems_RespacingTiesKeepsTheLastAuthorOfTheRenumberedItems(t *testing.T) {
	ctx := context.Background()
	mark := author(t, "mark:7")
	r := newRacer(t, app.WithAuthor(mark))
	list, err := r.other.Lists.Create(ctx, "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	tied := addItems(t, r.other, list.ID, "a", "b", "c")
	r.setRank(t, "a0", tied...)
	added, err := r.svc.Items.Add(ctx, list.ID, domain.ItemDraft{Title: "MID"}, domain.PlaceAfter(tied[0].ID))
	if err != nil {
		t.Fatal(err)
	}
	if added.CreatedBy != mark {
		t.Errorf("added item created_by = %q, want %s", added.CreatedBy, mark)
	}
	ranks := map[string]bool{}
	for _, it := range tied {
		got, err := r.other.Items.Get(ctx, it.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.UpdatedBy != domain.UserAuthor {
			t.Errorf("item %q updated_by = %q after its rank was renumbered, want user", got.Title, got.UpdatedBy)
		}
		ranks[got.Rank] = true
	}
	if len(ranks) != len(tied) {
		t.Errorf("tied items still share ranks: %v", ranks)
	}
}
