package app_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store/sqlite"
)

type fixedClock struct{ now time.Time }

func (c *fixedClock) Now() time.Time { return c.now }

func newServices(t *testing.T) *app.Services {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	st, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "blanc.db"), domain.BuiltinStatuses(), log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return app.NewServices(st, &fixedClock{now: time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC)}, log)
}

func titles(t *testing.T, svc *app.Services, listID int64) []string {
	t.Helper()
	items, err := svc.Items.ByList(context.Background(), listID, domain.ItemFilter{})
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.Title
	}
	return out
}

// addOne adds one item and returns it as stored.
func addOne(ctx context.Context, svc *app.Services, listID int64, draft domain.ItemDraft, at domain.Placement) (domain.Item, error) {
	return first(svc.Items.Add(ctx, listID, at, []domain.ItemDraft{draft}))
}

// current reads the item with the id as it is stored now.
func current(t *testing.T, svc *app.Services, id int64) domain.Item {
	t.Helper()
	it, err := svc.Items.Get(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return it
}

// first returns the first item a write stored.
func first(written domain.ItemsWritten, err error) (domain.Item, error) {
	if err != nil {
		return domain.Item{}, err
	}
	return written.Items[0], nil
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func addItems(t *testing.T, svc *app.Services, listID int64, names ...string) []domain.Item {
	t.Helper()
	items := make([]domain.Item, len(names))
	for i, name := range names {
		it, err := addOne(context.Background(), svc, listID, domain.ItemDraft{Title: name}, domain.PlaceBottom())
		if err != nil {
			t.Fatalf("add %q: %v", name, err)
		}
		items[i] = it
	}
	return items
}

func TestLists_FindByIDOrName(t *testing.T) {
	ctx := context.Background()
	svc := newServices(t)
	work, err := svc.Lists.Create(ctx, "Work", "sam")
	if err != nil {
		t.Fatal(err)
	}

	byID, err := svc.Lists.Find(ctx, "1")
	if err != nil || byID.ID != work.ID {
		t.Errorf("Find by id = %+v, %v", byID, err)
	}
	byName, err := svc.Lists.Find(ctx, "wOrK")
	if err != nil || byName.ID != work.ID || byName.Assignee != "sam" {
		t.Errorf("Find by name = %+v, %v", byName, err)
	}
	if _, err := svc.Lists.Find(ctx, "nope"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("Find missing: got %v, want ErrNotFound", err)
	}
}

func TestLists_FindTreatsOnlyPlainDigitsAsIDs(t *testing.T) {
	ctx := context.Background()
	svc := newServices(t)
	home, err := svc.Lists.Create(ctx, "Home", "")
	if err != nil {
		t.Fatal(err)
	}
	named := map[string]domain.List{}
	for _, name := range []string{"+1", "-3", "1e0", "\uff11"} {
		l, err := svc.Lists.Create(ctx, name, "")
		if err != nil {
			t.Fatalf("create %q: %v", name, err)
		}
		named[name] = l
	}
	for ref, want := range named {
		got, err := svc.Lists.Find(ctx, ref)
		if err != nil || got.ID != want.ID {
			t.Errorf("Find(%q) = %+v, %v; want list %q", ref, got, err, want.Name)
		}
	}
	for _, ref := range []string{" 1", "+01", "18446744073709551617"} {
		if got, err := svc.Lists.Find(ctx, ref); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("Find(%q) = %+v, %v; want a name lookup that finds nothing", ref, got, err)
		}
	}
	for _, ref := range []string{"1", "001"} {
		if got, err := svc.Lists.Find(ctx, ref); err != nil || got.ID != home.ID {
			t.Errorf("Find(%q) = %+v, %v; want list id %d", ref, got, err, home.ID)
		}
	}
}

func TestLists_Validation(t *testing.T) {
	ctx := context.Background()
	svc := newServices(t)
	for _, name := range []string{"", "   ", "123", "two\nlines"} {
		if _, err := svc.Lists.Create(ctx, name, ""); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("Create(%q): got %v, want ErrInvalid", name, err)
		}
	}
	if _, err := svc.Lists.Create(ctx, "Work", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Lists.Create(ctx, "work", ""); !errors.Is(err, domain.ErrAlreadyExists) {
		t.Errorf("duplicate: got %v, want ErrAlreadyExists", err)
	}
}

func TestLists_UpdateOnlyChangesGivenFields(t *testing.T) {
	ctx := context.Background()
	svc := newServices(t)
	l, _ := svc.Lists.Create(ctx, "Work", "sam")
	assignee := "alex"
	got, err := svc.Lists.Update(ctx, l, domain.ListPatch{Assignee: &assignee})
	if err != nil || got.Name != "Work" || got.Assignee != "alex" {
		t.Errorf("Update = %+v, %v", got, err)
	}
	found, _ := svc.Lists.Get(ctx, l.ID)
	if found.Assignee != "alex" {
		t.Errorf("update was not persisted: %+v", found)
	}
}

func TestItems_AddPlacements(t *testing.T) {
	ctx := context.Background()
	svc := newServices(t)
	list, _ := svc.Lists.Create(ctx, "Work", "")
	items := addItems(t, svc, list.ID, "b", "c")

	if _, err := addOne(ctx, svc, list.ID, domain.ItemDraft{Title: "a"}, domain.PlaceTop()); err != nil {
		t.Fatal(err)
	}
	if _, err := addOne(ctx, svc, list.ID, domain.ItemDraft{Title: "b2"}, domain.PlaceAfter(items[0].ID)); err != nil {
		t.Fatal(err)
	}
	if _, err := addOne(ctx, svc, list.ID, domain.ItemDraft{Title: "c0"}, domain.PlaceBefore(items[1].ID)); err != nil {
		t.Fatal(err)
	}
	if got, want := titles(t, svc, list.ID), []string{"a", "b", "b2", "c0", "c"}; !equal(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestItems_Move(t *testing.T) {
	ctx := context.Background()
	svc := newServices(t)
	list, _ := svc.Lists.Create(ctx, "Work", "")
	it := addItems(t, svc, list.ID, "one", "two", "three", "four")

	steps := []struct {
		name string
		id   int64
		at   domain.Placement
		want []string
	}{
		{"last to top", it[3].ID, domain.PlaceTop(), []string{"four", "one", "two", "three"}},
		{"first to bottom", it[3].ID, domain.PlaceBottom(), []string{"one", "two", "three", "four"}},
		{"before earlier", it[2].ID, domain.PlaceBefore(it[0].ID), []string{"three", "one", "two", "four"}},
		{"after later", it[2].ID, domain.PlaceAfter(it[1].ID), []string{"one", "two", "three", "four"}},
		{"after itself is a no-op", it[1].ID, domain.PlaceAfter(it[1].ID), []string{"one", "two", "three", "four"}},
		{"between neighbours", it[0].ID, domain.PlaceAfter(it[2].ID), []string{"two", "three", "one", "four"}},
	}
	for _, s := range steps {
		if _, err := svc.Items.Move(ctx, current(t, svc, s.id), s.at); err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
		if got := titles(t, svc, list.ID); !equal(got, s.want) {
			t.Errorf("%s: order = %v, want %v", s.name, got, s.want)
		}
	}

	other, _ := svc.Lists.Create(ctx, "Home", "")
	foreign := addItems(t, svc, other.ID, "elsewhere")[0]
	if _, err := first(svc.Items.Move(ctx, it[0], domain.PlaceAfter(foreign.ID))); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("anchor in another list: got %v, want ErrInvalid", err)
	}
}

func TestItems_ManyMovesKeepRanksShort(t *testing.T) {
	ctx := context.Background()
	svc := newServices(t)
	list, _ := svc.Lists.Create(ctx, "Work", "")
	it := addItems(t, svc, list.ID, "a", "b", "c")
	for range 50 {
		if _, err := first(svc.Items.Move(ctx, it[2], domain.PlaceBefore(it[1].ID))); err != nil {
			t.Fatal(err)
		}
		if _, err := first(svc.Items.Move(ctx, it[2], domain.PlaceAfter(it[1].ID))); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := svc.Items.Get(ctx, it[2].ID)
	if len(got.Rank) > 8 {
		t.Errorf("rank %q grew to %d chars after oscillating moves", got.Rank, len(got.Rank))
	}
}

func TestItems_StatusRules(t *testing.T) {
	ctx := context.Background()
	svc := newServices(t)
	list, _ := svc.Lists.Create(ctx, "Work", "")

	if _, err := addOne(ctx, svc, list.ID, domain.ItemDraft{Title: "x", Status: "nope"}, domain.PlaceBottom()); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown status on add: got %v, want ErrNotFound", err)
	}
	if _, err := addOne(ctx, svc, 999, domain.ItemDraft{Title: "x"}, domain.PlaceBottom()); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("unknown list on add: got %v, want ErrInvalid", err)
	}
	if _, err := addOne(ctx, svc, list.ID, domain.ItemDraft{Title: "  "}, domain.PlaceBottom()); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("blank title: got %v, want ErrInvalid", err)
	}

	if _, err := svc.Statuses.Add(ctx, "in-review", "In review", domain.CategoryActive); err != nil {
		t.Fatal(err)
	}
	it := addItems(t, svc, list.ID, "task")[0]
	review := "in-review"
	if got, err := first(svc.Items.Update(ctx, []domain.Item{it}, domain.ItemPatch{Status: &review})); err != nil || got.Status != review {
		t.Fatalf("custom status update = %+v, %v", got, err)
	}
	if err := svc.Statuses.Remove(ctx, "in-review"); !errors.Is(err, domain.ErrInUse) {
		t.Errorf("remove used status: got %v, want ErrInUse", err)
	}
}

func TestItems_ToggleUsesStatusCategory(t *testing.T) {
	ctx := context.Background()
	svc := newServices(t)
	list, _ := svc.Lists.Create(ctx, "Work", "")
	it := addItems(t, svc, list.ID, "task")[0]

	got, err := first(svc.Items.Toggle(ctx, it))
	if err != nil || got.Status != domain.StatusDone {
		t.Fatalf("first toggle = %+v, %v", got, err)
	}
	got, _ = first(svc.Items.Toggle(ctx, it))
	if got.Status != domain.StatusTodo {
		t.Errorf("second toggle status = %q, want todo", got.Status)
	}

	if _, err := svc.Statuses.Add(ctx, "shipped", "Shipped", domain.CategoryClosed); err != nil {
		t.Fatal(err)
	}
	shipped := "shipped"
	first(svc.Items.Update(ctx, []domain.Item{it}, domain.ItemPatch{Status: &shipped}))
	got, _ = first(svc.Items.Toggle(ctx, it))
	if got.Status != domain.StatusTodo {
		t.Errorf("toggling a custom closed status gave %q, want todo", got.Status)
	}
}

func TestStatuses_Rules(t *testing.T) {
	ctx := context.Background()
	svc := newServices(t)
	if err := svc.Statuses.Remove(ctx, domain.StatusDone); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("remove built-in: got %v, want ErrInvalid", err)
	}
	if _, err := svc.Statuses.Add(ctx, "Bad Key", "", domain.CategoryOpen); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("bad key: got %v, want ErrInvalid", err)
	}
	if _, err := svc.Statuses.Add(ctx, "later", "", "weird"); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("bad category: got %v, want ErrInvalid", err)
	}
	s, err := svc.Statuses.Add(ctx, "later", "", domain.CategoryOpen)
	if err != nil || s.Name != "later" || s.Builtin {
		t.Errorf("Add = %+v, %v", s, err)
	}
	if err := svc.Statuses.Remove(ctx, "later"); err != nil {
		t.Errorf("remove custom: %v", err)
	}
}

func TestItems_MoveToList(t *testing.T) {
	ctx := context.Background()
	svc := newServices(t)
	from, _ := svc.Lists.Create(ctx, "From", "")
	to, _ := svc.Lists.Create(ctx, "To", "")
	src := addItems(t, svc, from.ID, "one", "two")
	dst := addItems(t, svc, to.ID, "x", "y")

	moved, err := first(svc.Items.MoveToList(ctx, src[0], to.ID, domain.PlaceAfter(dst[0].ID)))
	if err != nil || moved.ListID != to.ID {
		t.Fatalf("MoveToList = %+v, %v", moved, err)
	}
	if got, want := titles(t, svc, to.ID), []string{"x", "one", "y"}; !equal(got, want) {
		t.Errorf("target order = %v, want %v", got, want)
	}
	if got, want := titles(t, svc, from.ID), []string{"two"}; !equal(got, want) {
		t.Errorf("source order = %v, want %v", got, want)
	}

	if _, err := first(svc.Items.MoveToList(ctx, src[1], 999, domain.PlaceBottom())); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("missing target list: got %v, want ErrNotFound", err)
	}
	if _, err := first(svc.Items.MoveToList(ctx, src[1], to.ID, domain.PlaceBefore(src[1].ID))); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("anchor outside the target list: got %v, want ErrInvalid", err)
	}
	same, err := first(svc.Items.MoveToList(ctx, dst[1], to.ID, domain.PlaceTop()))
	if err != nil || same.ListID != to.ID {
		t.Fatalf("same-list move = %+v, %v", same, err)
	}
	if got := titles(t, svc, to.ID); got[0] != "y" {
		t.Errorf("same-list move should reorder: %v", got)
	}
}
