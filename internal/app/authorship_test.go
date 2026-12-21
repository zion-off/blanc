package app_test

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store/sqlite"
)

func openSQLite(t *testing.T) *sqlite.Store {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	st, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "blanc.db"), domain.BuiltinStatuses(), log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func servicesFor(st app.Store, opts ...app.Option) *app.Services {
	clock := &fixedClock{now: time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC)}
	return app.NewServices(st, clock, slog.New(slog.NewTextHandler(io.Discard, nil)), opts...)
}

func TestAuthor_DefaultsToTheUserOnRecords(t *testing.T) {
	ctx := context.Background()
	svc := servicesFor(openSQLite(t))
	list, err := svc.Lists.Create(ctx, "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	item, err := addOne(ctx, svc, list.ID, domain.ItemDraft{Title: "a"}, domain.PlaceBottom())
	if err != nil {
		t.Fatal(err)
	}
	stored, err := svc.Items.Get(ctx, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if list.CreatedBy != domain.UserAuthor || stored.CreatedBy != domain.UserAuthor || stored.UpdatedBy != domain.UserAuthor {
		t.Errorf("list %+v, item %+v: want every author to be user", list, stored)
	}
}

func TestAuthor_IsRecordedOnEveryKindOfChange(t *testing.T) {
	ctx := context.Background()
	claude := author(t, "claude:abc")
	svc := servicesFor(openSQLite(t), app.WithAuthor(claude))
	list, err := svc.Lists.Create(ctx, "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	item, err := addOne(ctx, svc, list.ID, domain.ItemDraft{Title: "a"}, domain.PlaceBottom())
	if err != nil {
		t.Fatal(err)
	}
	status := domain.StatusDone
	updated, err := first(svc.Items.Update(ctx, []domain.Item{item}, domain.ItemPatch{Status: &status}))
	if err != nil {
		t.Fatal(err)
	}
	archived, err := svc.Lists.SetArchived(ctx, list, true)
	if err != nil {
		t.Fatal(err)
	}
	if item.CreatedBy != claude || updated.CreatedBy != claude || updated.UpdatedBy != claude || archived.UpdatedBy != claude {
		t.Errorf("item %+v, updated %+v, archived %+v: want claude:abc everywhere", item, updated, archived)
	}
}

func TestAuthor_ChangesTheLastAuthorButNotTheCreator(t *testing.T) {
	ctx := context.Background()
	mark := author(t, "mark:7")
	st := openSQLite(t)
	creator := servicesFor(st)
	list, err := creator.Lists.Create(ctx, "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	item, err := addOne(ctx, creator, list.ID, domain.ItemDraft{Title: "a"}, domain.PlaceBottom())
	if err != nil {
		t.Fatal(err)
	}

	title := "b"
	updated, err := first(servicesFor(st, app.WithAuthor(mark)).Items.Update(ctx, []domain.Item{item}, domain.ItemPatch{Title: &title}))
	if err != nil {
		t.Fatal(err)
	}
	if updated.CreatedBy != domain.UserAuthor || updated.UpdatedBy != mark {
		t.Errorf("created_by = %q, updated_by = %q; want user and %s", updated.CreatedBy, updated.UpdatedBy, mark)
	}
	stored, err := creator.Items.Get(ctx, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.CreatedBy != domain.UserAuthor || stored.UpdatedBy != mark {
		t.Errorf("stored created_by = %q, updated_by = %q; want user and %s", stored.CreatedBy, stored.UpdatedBy, mark)
	}
}

func TestAuthor_CreatorCanBeReplacedAndTheChangeIsRecordedUnderTheCaller(t *testing.T) {
	ctx := context.Background()
	mark, claude := author(t, "mark:7"), author(t, "claude:abc")
	st := openSQLite(t)
	creator := servicesFor(st)
	list, err := creator.Lists.Create(ctx, "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	item, err := addOne(ctx, creator, list.ID, domain.ItemDraft{Title: "a"}, domain.PlaceBottom())
	if err != nil {
		t.Fatal(err)
	}

	updated, err := first(servicesFor(st, app.WithAuthor(mark)).Items.Update(ctx, []domain.Item{item}, domain.ItemPatch{Creator: &claude}))
	if err != nil {
		t.Fatal(err)
	}
	stored, err := creator.Items.Get(ctx, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	for name, got := range map[string]domain.Item{"returned": updated, "stored": stored} {
		if got.CreatedBy != claude || got.UpdatedBy != mark || !got.CreatedAt.Equal(item.CreatedAt) {
			t.Errorf("%s item %+v: want created_by claude:abc, updated_by mark:7 and created_at kept", name, got)
		}
	}
}

type creatorDroppingStore struct{ app.Store }

func (s creatorDroppingStore) Items() app.ItemRepository {
	return creatorDroppingItems{s.Store.Items()}
}

type creatorDroppingItems struct{ app.ItemRepository }

func (r creatorDroppingItems) Update(ctx context.Context, updates []domain.ItemUpdate) (domain.ItemsWritten, error) {
	updates = slices.Clone(updates)
	for i, u := range updates {
		stored, err := r.Get(ctx, []int64{u.Item.ID})
		if err != nil {
			return domain.ItemsWritten{}, err
		}
		updates[i].Item.CreatedBy = stored[0].CreatedBy
	}
	return r.ItemRepository.Update(ctx, updates)
}

func TestAuthor_CreatorChangeFailsWhenTheStoreDoesNotSaveIt(t *testing.T) {
	ctx := context.Background()
	claude := author(t, "claude:abc")
	st := openSQLite(t)
	svc := servicesFor(creatorDroppingStore{st})
	list, err := svc.Lists.Create(ctx, "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	item, err := addOne(ctx, svc, list.ID, domain.ItemDraft{Title: "a"}, domain.PlaceBottom())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := first(svc.Items.Update(ctx, []domain.Item{item}, domain.ItemPatch{Creator: &claude})); err == nil || !strings.Contains(err.Error(), "does not support changing the creator") {
		t.Fatalf("Update = %v, want an error saying the store does not support changing the creator", err)
	}
	title := "b"
	if _, err := first(svc.Items.Update(ctx, []domain.Item{item}, domain.ItemPatch{Title: &title})); err != nil {
		t.Errorf("an update that keeps the creator must still work: %v", err)
	}
}

func TestMetadata_PatchesChangeOnlyTheNamedKeys(t *testing.T) {
	ctx := context.Background()
	svc := servicesFor(openSQLite(t))
	list, err := svc.Lists.Create(ctx, "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	item, err := addOne(ctx, svc, list.ID, domain.ItemDraft{Title: "a", Meta: domain.Meta{"a": "1", "b": "2"}}, domain.PlaceBottom())
	if err != nil {
		t.Fatal(err)
	}
	patch := domain.ItemPatch{Meta: domain.MetaPatch{Set: domain.Meta{"b": "3", "c": "4"}, Unset: []string{"a"}}}
	if _, err := first(svc.Items.Update(ctx, []domain.Item{item}, patch)); err != nil {
		t.Fatal(err)
	}
	stored, err := svc.Items.Get(ctx, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Meta) != 2 || stored.Meta["b"] != "3" || stored.Meta["c"] != "4" {
		t.Errorf("meta = %v, want b=3 and c=4", stored.Meta)
	}
}

func TestAuthor_RetentionSweepsAreRecordedUnderTheRetentionAuthor(t *testing.T) {
	ctx := context.Background()
	st := openSQLite(t)
	idle := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if _, err := app.NewServices(st, &fixedClock{now: idle}, log).Lists.Create(ctx, "Old", ""); err != nil {
		t.Fatal(err)
	}
	sink := &captured{}
	svc := servicesFor(st, app.WithAuthor(author(t, "claude:abc")), app.WithEventSink(sink))
	if err := svc.Sweeper.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	lists, err := svc.Lists.All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(lists) != 1 || !lists[0].Archived || lists[0].UpdatedBy != domain.RetentionAuthor {
		t.Fatalf("lists after the sweep = %+v, want Old archived by %v", lists, domain.RetentionAuthor)
	}
	events := sink.all()
	if len(events) != 1 || events[0].Author != domain.RetentionAuthor {
		t.Fatalf("events = %+v, want one list.archived by %v", events, domain.RetentionAuthor)
	}
}
