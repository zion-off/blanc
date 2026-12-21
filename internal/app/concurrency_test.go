package app_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"maps"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store/sqlite"
)

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type hooks struct {
	mu          sync.Mutex
	itemRead    func(id int64)
	listRead    func(id int64)
	byList      func(listID int64)
	itemWrite   func(item domain.Item) error
	itemWritten func(item domain.Item)
}

func (h *hooks) fire(pick func(*hooks) func(int64), id int64) {
	h.mu.Lock()
	fn := pick(h)
	h.mu.Unlock()
	if fn != nil {
		fn(id)
	}
}

func (h *hooks) set(apply func(*hooks)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	apply(h)
}

type hookedItems struct {
	app.ItemRepository
	h *hooks
}

func (r hookedItems) Get(ctx context.Context, ids []int64) ([]domain.Item, error) {
	items, err := r.ItemRepository.Get(ctx, ids)
	for _, id := range ids {
		r.h.fire(func(h *hooks) func(int64) { return h.itemRead }, id)
	}
	return items, err
}

func (r hookedItems) ByLists(ctx context.Context, scope domain.ListScope, filter domain.ItemFilter) ([]domain.ListItems, error) {
	lists, err := r.ItemRepository.ByLists(ctx, scope, filter)
	for _, id := range scope.ListIDs {
		r.h.fire(func(h *hooks) func(int64) { return h.byList }, id)
	}
	return lists, err
}

func (r hookedItems) Update(ctx context.Context, updates []domain.ItemUpdate) (domain.ItemsWritten, error) {
	r.h.mu.Lock()
	write, written := r.h.itemWrite, r.h.itemWritten
	r.h.mu.Unlock()
	for _, u := range updates {
		if write != nil {
			if err := write(u.Item); err != nil {
				return domain.ItemsWritten{}, err
			}
		}
	}
	out, err := r.ItemRepository.Update(ctx, updates)
	if err != nil {
		return domain.ItemsWritten{}, err
	}
	for _, it := range out.Items {
		if written != nil {
			written(it)
		}
	}
	return out, nil
}

type hookedLists struct {
	app.ListRepository
	h *hooks
}

func (r hookedLists) Get(ctx context.Context, id int64) (domain.List, error) {
	l, err := r.ListRepository.Get(ctx, id)
	r.h.fire(func(h *hooks) func(int64) { return h.listRead }, id)
	return l, err
}

type hookedStore struct {
	app.Store
	h *hooks
}

func (s hookedStore) Items() app.ItemRepository { return hookedItems{s.Store.Items(), s.h} }

func (s hookedStore) Lists() app.ListRepository { return hookedLists{s.Store.Lists(), s.h} }

type racer struct {
	svc   *app.Services
	other *app.Services
	raw   app.Store
	path  string
	hooks *hooks
	logs  *lockedBuffer
}

// newRacer opens two stores on one database, as two blanc processes would.
// svc runs on the first through hooks that let a test make other write
// between svc's read and its write.
func newRacer(t *testing.T, opts ...app.Option) *racer {
	t.Helper()
	path := filepath.Join(t.TempDir(), "blanc.db")
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	logs := &lockedBuffer{}
	log := slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	clock := &fixedClock{now: time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC)}
	open := func() app.Store {
		st, err := sqlite.Open(context.Background(), path, domain.BuiltinStatuses(), quiet)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { st.Close() })
		return st
	}
	h := &hooks{}
	raw := open()
	return &racer{
		svc:   app.NewServices(hookedStore{open(), h}, clock, log, opts...),
		other: app.NewServices(raw, clock, quiet),
		raw:   raw,
		path:  path,
		hooks: h,
		logs:  logs,
	}
}

func (r *racer) setRank(t *testing.T, key string, items ...domain.Item) {
	t.Helper()
	db, err := sql.Open("sqlite", r.path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, it := range items {
		if _, err := db.Exec("UPDATE items SET rank = ? WHERE id = ?", key, it.ID); err != nil {
			t.Fatalf("set rank of item %d to %q: %v", it.ID, key, err)
		}
	}
}

func once(fn func()) func(int64) {
	var o sync.Once
	return func(int64) { o.Do(fn) }
}

func TestItems_MoveKeepsConcurrentRename(t *testing.T) {
	ctx := context.Background()
	r := newRacer(t)
	list, err := r.svc.Lists.Create(ctx, "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	it := addItems(t, r.svc, list.ID, "one", "two", "three")
	renamed := "renamed"
	r.hooks.set(func(h *hooks) {
		h.itemRead = once(func() {
			if _, err := r.other.Items.Update(ctx, it[2].ID, domain.ItemPatch{Title: &renamed}); err != nil {
				t.Error(err)
			}
		})
	})
	if _, err := r.svc.Items.Move(ctx, it[2].ID, domain.PlaceTop()); err != nil {
		t.Fatal(err)
	}
	if got, want := titles(t, r.other, list.ID), []string{"renamed", "one", "two"}; !equal(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestItems_UpdateKeepsConcurrentListMove(t *testing.T) {
	ctx := context.Background()
	r := newRacer(t)
	from, err := r.svc.Lists.Create(ctx, "From", "")
	if err != nil {
		t.Fatal(err)
	}
	to, err := r.svc.Lists.Create(ctx, "To", "")
	if err != nil {
		t.Fatal(err)
	}
	it := addItems(t, r.svc, from.ID, "task")[0]
	title := "retitled"
	r.hooks.set(func(h *hooks) {
		h.itemRead = once(func() {
			if _, err := r.other.Items.MoveToList(ctx, it.ID, to.ID, domain.PlaceBottom()); err != nil {
				t.Error(err)
			}
		})
	})
	if _, err := r.svc.Items.Update(ctx, it.ID, domain.ItemPatch{Title: &title}); err != nil {
		t.Fatal(err)
	}
	got, err := r.other.Items.Get(ctx, it.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ListID != to.ID || got.Title != title {
		t.Errorf("item = %+v, want it in list %d titled %q", got, to.ID, title)
	}
}

func TestItems_UpdateKeepsConcurrentToggle(t *testing.T) {
	ctx := context.Background()
	r := newRacer(t)
	list, err := r.svc.Lists.Create(ctx, "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	it := addItems(t, r.svc, list.ID, "task")[0]
	title := "retitled"
	r.hooks.set(func(h *hooks) {
		h.itemRead = once(func() {
			if _, err := r.other.Items.Toggle(ctx, it.ID); err != nil {
				t.Error(err)
			}
		})
	})
	if _, err := r.svc.Items.Update(ctx, it.ID, domain.ItemPatch{Title: &title}); err != nil {
		t.Fatal(err)
	}
	got, err := r.other.Items.Get(ctx, it.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.StatusDone || got.Title != title {
		t.Errorf("item = %+v, want it done and titled %q", got, title)
	}
}

func TestItems_ConcurrentTogglesBothCount(t *testing.T) {
	ctx := context.Background()
	r := newRacer(t)
	list, err := r.svc.Lists.Create(ctx, "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	it := addItems(t, r.svc, list.ID, "task")[0]
	r.hooks.set(func(h *hooks) {
		h.itemRead = once(func() {
			if _, err := r.other.Items.Toggle(ctx, it.ID); err != nil {
				t.Error(err)
			}
		})
	})
	toggled, err := r.svc.Items.Toggle(ctx, it.ID)
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.other.Items.Get(ctx, it.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.StatusTodo || toggled.Status != domain.StatusTodo {
		t.Errorf("after two toggles status = %q (returned %q), want todo", got.Status, toggled.Status)
	}
}

func TestLists_UpdateKeepsConcurrentChange(t *testing.T) {
	ctx := context.Background()
	r := newRacer(t)
	list, err := r.svc.Lists.Create(ctx, "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	name, assignee := "Office", "sam"
	r.hooks.set(func(h *hooks) {
		h.listRead = once(func() {
			if _, err := r.other.Lists.Update(ctx, list.ID, domain.ListPatch{Name: &name}); err != nil {
				t.Error(err)
			}
		})
	})
	if _, err := r.svc.Lists.Update(ctx, list.ID, domain.ListPatch{Assignee: &assignee}); err != nil {
		t.Fatal(err)
	}
	got, err := r.other.Lists.Get(ctx, list.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != name || got.Assignee != assignee {
		t.Errorf("list = %+v, want it named %q and assigned to %q", got, name, assignee)
	}
}

func TestItems_UpdateKeepsMetadataKeysSetByAConcurrentWriter(t *testing.T) {
	ctx := context.Background()
	r := newRacer(t)
	list, err := r.svc.Lists.Create(ctx, "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	it := addItems(t, r.svc, list.ID, "task")[0]
	r.hooks.set(func(h *hooks) {
		h.itemRead = once(func() {
			patch := domain.ItemPatch{Meta: domain.MetaPatch{Set: domain.Meta{"ci": "green"}}}
			if _, err := r.other.Items.Update(ctx, it.ID, patch); err != nil {
				t.Error(err)
			}
		})
	})
	patch := domain.ItemPatch{Meta: domain.MetaPatch{Set: domain.Meta{"pr": "12"}}}
	if _, err := r.svc.Items.Update(ctx, it.ID, patch); err != nil {
		t.Fatal(err)
	}
	got, err := r.other.Items.Get(ctx, it.ID)
	if err != nil {
		t.Fatal(err)
	}
	if want := (domain.Meta{"ci": "green", "pr": "12"}); !maps.Equal(got.Meta, want) {
		t.Errorf("meta = %v, want %v", got.Meta, want)
	}
}

func TestLists_UpdateKeepsMetadataKeysSetByAConcurrentWriter(t *testing.T) {
	ctx := context.Background()
	r := newRacer(t)
	list, err := r.svc.Lists.Create(ctx, "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	r.hooks.set(func(h *hooks) {
		h.listRead = once(func() {
			patch := domain.ListPatch{Meta: domain.MetaPatch{Set: domain.Meta{"mark.run": "7"}}}
			if _, err := r.other.Lists.Update(ctx, list.ID, patch); err != nil {
				t.Error(err)
			}
		})
	})
	patch := domain.ListPatch{Meta: domain.MetaPatch{Set: domain.Meta{"claude.session": "abc"}}}
	if _, err := r.svc.Lists.Update(ctx, list.ID, patch); err != nil {
		t.Fatal(err)
	}
	got, err := r.other.Lists.Get(ctx, list.ID)
	if err != nil {
		t.Fatal(err)
	}
	if want := (domain.Meta{"mark.run": "7", "claude.session": "abc"}); !maps.Equal(got.Meta, want) {
		t.Errorf("meta = %v, want %v", got.Meta, want)
	}
}

func TestLists_SetArchivedKeepsConcurrentRename(t *testing.T) {
	ctx := context.Background()
	r := newRacer(t)
	list, err := r.svc.Lists.Create(ctx, "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	name := "Office"
	r.hooks.set(func(h *hooks) {
		h.listRead = once(func() {
			if _, err := r.other.Lists.Update(ctx, list.ID, domain.ListPatch{Name: &name}); err != nil {
				t.Error(err)
			}
		})
	})
	if _, err := r.svc.Lists.SetArchived(ctx, list.ID, true); err != nil {
		t.Fatal(err)
	}
	got, err := r.other.Lists.Get(ctx, list.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != name || !got.Archived {
		t.Errorf("list = %+v, want it archived and named %q", got, name)
	}
}

func TestItems_ConflictSurfacesAfterOneRetry(t *testing.T) {
	ctx := context.Background()
	r := newRacer(t)
	list, err := r.svc.Lists.Create(ctx, "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	it := addItems(t, r.svc, list.ID, "task")[0]
	reads := 0
	r.hooks.set(func(h *hooks) {
		h.itemRead = func(int64) {
			reads++
			if _, err := r.other.Items.Toggle(ctx, it.ID); err != nil {
				t.Error(err)
			}
		}
	})
	title := "retitled"
	if _, err := r.svc.Items.Update(ctx, it.ID, domain.ItemPatch{Title: &title}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("got %v, want ErrConflict", err)
	}
	if reads != 2 {
		t.Errorf("item read %d times, want 2 (one retry)", reads)
	}
	logs := r.logs.String()
	if !strings.Contains(logs, `level=DEBUG msg="update item raced a concurrent change; retrying"`) ||
		!strings.Contains(logs, `level=WARN msg="update item failed"`) {
		t.Errorf("want a debug retry line and a warning for the surfaced conflict, got:\n%s", logs)
	}
	if got, err := r.other.Items.Get(ctx, it.ID); err != nil || got.Title != "task" {
		t.Errorf("a surfaced conflict must not write: %+v, %v", got, err)
	}
}

func TestLists_ConflictSurfacesAfterOneRetry(t *testing.T) {
	ctx := context.Background()
	r := newRacer(t)
	list, err := r.svc.Lists.Create(ctx, "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	reads := 0
	r.hooks.set(func(h *hooks) {
		h.listRead = func(int64) {
			reads++
			assignee := strings.Repeat("x", reads)
			if _, err := r.other.Lists.Update(ctx, list.ID, domain.ListPatch{Assignee: &assignee}); err != nil {
				t.Fatal(err)
			}
		}
	})
	name := "Office"
	if _, err := r.svc.Lists.Update(ctx, list.ID, domain.ListPatch{Name: &name}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("got %v, want ErrConflict", err)
	}
	if reads != 2 {
		t.Errorf("list read %d times, want 2 (one retry)", reads)
	}
	if !strings.Contains(r.logs.String(), `level=WARN msg="update list failed"`) {
		t.Errorf("want a warning for the surfaced conflict, got:\n%s", r.logs)
	}
}

func TestItems_MoveOfDeletedItemIsNotFound(t *testing.T) {
	ctx := context.Background()
	r := newRacer(t)
	list, err := r.svc.Lists.Create(ctx, "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	it := addItems(t, r.svc, list.ID, "one", "two")
	r.hooks.set(func(h *hooks) {
		h.itemRead = once(func() {
			if err := r.other.Items.Delete(ctx, it[1].ID); err != nil {
				t.Error(err)
			}
		})
	})
	if _, err := r.svc.Items.Move(ctx, it[1].ID, domain.PlaceTop()); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("got %v, want ErrNotFound", err)
	}
}
