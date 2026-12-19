package app_test

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store/sqlite"
)

func openSQLite(t *testing.T) *sqlite.Store {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	st, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "blanc.db"), log)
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
	item, err := svc.Items.Add(ctx, list.ID, domain.ItemDraft{Title: "a"}, domain.PlaceBottom())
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
	item, err := svc.Items.Add(ctx, list.ID, domain.ItemDraft{Title: "a"}, domain.PlaceBottom())
	if err != nil {
		t.Fatal(err)
	}
	status := domain.StatusDone
	updated, err := svc.Items.Update(ctx, item.ID, domain.ItemPatch{Status: &status})
	if err != nil {
		t.Fatal(err)
	}
	archived, err := svc.Lists.SetArchived(ctx, list.ID, true)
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
	item, err := creator.Items.Add(ctx, list.ID, domain.ItemDraft{Title: "a"}, domain.PlaceBottom())
	if err != nil {
		t.Fatal(err)
	}

	title := "b"
	updated, err := servicesFor(st, app.WithAuthor(mark)).Items.Update(ctx, item.ID, domain.ItemPatch{Title: &title})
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

func TestMetadata_PatchesChangeOnlyTheNamedKeys(t *testing.T) {
	ctx := context.Background()
	svc := servicesFor(openSQLite(t))
	list, err := svc.Lists.Create(ctx, "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	item, err := svc.Items.Add(ctx, list.ID, domain.ItemDraft{Title: "a", Meta: domain.Meta{"a": "1", "b": "2"}}, domain.PlaceBottom())
	if err != nil {
		t.Fatal(err)
	}
	patch := domain.ItemPatch{Meta: domain.MetaPatch{Set: domain.Meta{"b": "3", "c": "4"}, Unset: []string{"a"}}}
	if _, err := svc.Items.Update(ctx, item.ID, patch); err != nil {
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
