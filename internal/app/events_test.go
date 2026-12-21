package app_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store/sqlite"
)

type captured struct {
	mu     sync.Mutex
	events []domain.Event
}

func (c *captured) Publish(_ context.Context, events ...domain.Event) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.events = append(c.events, events...)
}

func (c *captured) names() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	names := make([]string, len(c.events))
	for i, e := range c.events {
		names[i] = e.Name
	}
	return names
}

func (c *captured) reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.events = nil
}

func newObservedServices(t *testing.T, opts ...app.Option) (*app.Services, *captured) {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	st, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "blanc.db"), domain.BuiltinStatuses(), log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	sink := &captured{}
	clock := &fixedClock{now: time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC)}
	return app.NewServices(st, clock, log, append([]app.Option{app.WithEventSink(sink)}, opts...)...), sink
}

func TestEvents_EmittedForEveryMutation(t *testing.T) {
	ctx := context.Background()
	svc, sink := newObservedServices(t)

	list, _ := svc.Lists.Create(ctx, "Work", "")
	item, _ := addOne(ctx, svc, list.ID, domain.ItemDraft{Title: "a"}, domain.PlaceBottom())
	second, _ := addOne(ctx, svc, list.ID, domain.ItemDraft{Title: "b"}, domain.PlaceBottom())
	assignee := "sam"
	first(svc.Items.Update(ctx, []domain.Item{item}, domain.ItemPatch{Assignee: &assignee}))
	first(svc.Items.Toggle(ctx, item))
	first(svc.Items.Move(ctx, second, domain.PlaceTop()))
	svc.Items.Delete(ctx, []domain.Item{second})
	svc.Statuses.Add(ctx, "later", "", domain.CategoryOpen)
	svc.Statuses.Remove(ctx, "later")
	name := "Renamed"
	svc.Lists.Update(ctx, list, domain.ListPatch{Name: &name})
	svc.Lists.Delete(ctx, list)

	want := []string{
		"list.created", "item.created", "item.created",
		"item.updated",
		"item.updated", "item.status_changed",
		"item.moved", "item.deleted",
		"status.created", "status.deleted",
		"list.updated", "list.deleted",
	}
	got := sink.names()
	if len(got) != len(want) {
		t.Fatalf("events = %v\nwant     %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("event %d = %q, want %q (all: %v)", i, got[i], want[i], got)
		}
	}
}

func TestEvents_CarryTheAffectedEntity(t *testing.T) {
	ctx := context.Background()
	svc, sink := newObservedServices(t)
	list, _ := svc.Lists.Create(ctx, "Work", "")
	item, _ := addOne(ctx, svc, list.ID, domain.ItemDraft{Title: "ship"}, domain.PlaceBottom())
	sink.reset()

	first(svc.Items.Toggle(ctx, item))
	var changed domain.Event
	for _, e := range sink.events {
		if e.Name == domain.EventItemStatusChanged {
			changed = e
		}
	}
	if changed.Item == nil || changed.Item.Title != "ship" || changed.Item.Status != domain.StatusDone || changed.PreviousStatus != domain.StatusTodo {
		t.Errorf("status_changed event = %+v", changed)
	}

	sink.reset()
	svc.Items.Delete(ctx, []domain.Item{item})
	if len(sink.events) != 1 || sink.events[0].Item == nil || sink.events[0].Item.Title != "ship" {
		t.Errorf("deleted event must carry the removed item: %+v", sink.events)
	}
}

func TestEvents_NotEmittedOnFailure(t *testing.T) {
	ctx := context.Background()
	svc, sink := newObservedServices(t)
	svc.Lists.Create(ctx, "", "")
	svc.Items.Delete(ctx, []domain.Item{{ID: 404}})
	svc.Lists.Delete(ctx, domain.List{ID: 404})
	svc.Statuses.Remove(ctx, domain.StatusDone)
	if names := sink.names(); len(names) != 0 {
		t.Errorf("failed operations published %v", names)
	}
}

func TestEvents_MoveToListCarriesPreviousList(t *testing.T) {
	ctx := context.Background()
	svc, sink := newObservedServices(t)
	from, _ := svc.Lists.Create(ctx, "From", "")
	to, _ := svc.Lists.Create(ctx, "To", "")
	item, _ := addOne(ctx, svc, from.ID, domain.ItemDraft{Title: "t"}, domain.PlaceBottom())
	sink.reset()

	first(svc.Items.MoveToList(ctx, item, to.ID, domain.PlaceBottom()))
	if len(sink.events) != 1 || sink.events[0].Name != domain.EventItemMoved || sink.events[0].PreviousListID != from.ID || sink.events[0].Item.ListID != to.ID {
		t.Errorf("events = %+v", sink.events)
	}
}

func TestEvents_ChangesCarryTheRecordAsItWas(t *testing.T) {
	ctx := context.Background()
	svc, sink := newObservedServices(t)
	list, _ := svc.Lists.Create(ctx, "Work", "")
	other, _ := svc.Lists.Create(ctx, "Other", "")
	item, _ := addOne(ctx, svc, list.ID, domain.ItemDraft{Title: "a"}, domain.PlaceBottom())
	addOne(ctx, svc, list.ID, domain.ItemDraft{Title: "b"}, domain.PlaceBottom())
	for _, e := range sink.events {
		if e.PreviousItem != nil || e.PreviousList != nil {
			t.Errorf("%s carries a previous record: %+v", e.Name, e)
		}
	}
	sink.reset()

	assignee := "ci:build"
	first(svc.Items.Update(ctx, []domain.Item{item}, domain.ItemPatch{Assignee: &assignee}))
	first(svc.Items.Toggle(ctx, item))
	first(svc.Items.Move(ctx, item, domain.PlaceBottom()))
	first(svc.Items.MoveToList(ctx, item, other.ID, domain.PlaceBottom()))
	name := "Renamed"
	svc.Lists.Update(ctx, list, domain.ListPatch{Name: &name})
	svc.Lists.SetArchived(ctx, list, true)

	type previous struct {
		event, assignee, status string
		listID                  int64
	}
	want := []previous{
		{domain.EventItemUpdated, "", domain.StatusTodo, list.ID},
		{domain.EventItemUpdated, assignee, domain.StatusTodo, list.ID},
		{domain.EventItemStatusChanged, assignee, domain.StatusTodo, list.ID},
		{domain.EventItemMoved, assignee, domain.StatusDone, list.ID},
		{domain.EventItemMoved, assignee, domain.StatusDone, list.ID},
	}
	var gotItems []previous
	var gotLists []string
	for _, e := range sink.events {
		switch {
		case e.PreviousItem != nil:
			gotItems = append(gotItems, previous{e.Name, e.PreviousItem.Assignee, e.PreviousItem.Status, e.PreviousItem.ListID})
		case e.PreviousList != nil:
			gotLists = append(gotLists, fmt.Sprintf("%s archived=%v", e.PreviousList.Name, e.PreviousList.Archived))
		default:
			t.Errorf("%s carries no previous record", e.Name)
		}
	}
	if !slices.Equal(gotItems, want) {
		t.Errorf("previous items = %+v, want %+v", gotItems, want)
	}
	if want := []string{"Work archived=false", "Renamed archived=false"}; !slices.Equal(gotLists, want) {
		t.Errorf("previous lists = %v, want %v", gotLists, want)
	}
}

func TestEvents_ArchivingPublishesOnlyOnChange(t *testing.T) {
	ctx := context.Background()
	svc, sink := newObservedServices(t)
	list, _ := svc.Lists.Create(ctx, "Work", "")
	sink.reset()

	for _, archived := range []bool{true, true, false, false} {
		next, err := svc.Lists.SetArchived(ctx, list, archived)
		if err != nil {
			t.Fatal(err)
		}
		list = next
	}

	want := []string{domain.EventListArchived, domain.EventListUnarchived}
	got := sink.names()
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("events = %v, want %v", got, want)
	}
	if !sink.events[0].List.Archived || sink.events[1].List.Archived {
		t.Errorf("events carry the wrong archive state: %+v, %+v", sink.events[0].List, sink.events[1].List)
	}
}

func TestEvents_AMoveToThePlaceAnItemHasPublishesNothing(t *testing.T) {
	ctx := context.Background()
	svc, sink := newObservedServices(t)
	list, _ := svc.Lists.Create(ctx, "Work", "")
	item := addItems(t, svc, list.ID, "one")[0]
	sink.reset()

	if _, err := first(svc.Items.Move(ctx, item, domain.PlaceAfter(item.ID))); err != nil {
		t.Fatal(err)
	}
	if names := sink.names(); len(names) != 0 {
		t.Errorf("events = %v, want none for a move that changes nothing", names)
	}
}

func TestLists_SetArchivedFailsForMissingList(t *testing.T) {
	svc, sink := newObservedServices(t)
	if _, err := svc.Lists.SetArchived(context.Background(), domain.List{ID: 404, UpdatedAt: time.Now()}, true); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("got %v, want ErrNotFound", err)
	}
	if names := sink.names(); len(names) != 0 {
		t.Errorf("failed archive published %v", names)
	}
}

func author(t *testing.T, raw string) domain.Author {
	t.Helper()
	a, err := domain.ParseAuthor(raw)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func changeEverything(t *testing.T, svc *app.Services) {
	t.Helper()
	ctx := context.Background()
	list, err := svc.Lists.Create(ctx, "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	item, err := addOne(ctx, svc, list.ID, domain.ItemDraft{Title: "a"}, domain.PlaceBottom())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first(svc.Items.Toggle(ctx, item)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Lists.SetArchived(ctx, list, true); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Statuses.Add(ctx, "later", "", domain.CategoryOpen); err != nil {
		t.Fatal(err)
	}
}

func TestEvents_AuthorDefaultsToTheUser(t *testing.T) {
	svc, sink := newObservedServices(t)
	changeEverything(t, svc)
	if len(sink.events) == 0 {
		t.Fatal("no events")
	}
	for _, e := range sink.events {
		if e.Author != domain.UserAuthor {
			t.Errorf("event %s author = %q, want user", e.Name, e.Author)
		}
	}
}

func TestEvents_CarryTheConfiguredAuthor(t *testing.T) {
	claude := author(t, "claude:abc")
	svc, sink := newObservedServices(t, app.WithAuthor(claude))
	changeEverything(t, svc)
	if len(sink.events) == 0 {
		t.Fatal("no events")
	}
	for _, e := range sink.events {
		if e.Author != claude {
			t.Errorf("event %s author = %q, want %s", e.Name, e.Author, claude)
		}
	}
}

func TestEvents_UnsetAuthorFallsBackToTheUser(t *testing.T) {
	svc, sink := newObservedServices(t, app.WithAuthor(domain.Author{}))
	changeEverything(t, svc)
	for _, e := range sink.events {
		if e.Author != domain.UserAuthor {
			t.Errorf("event %s author = %q, want user", e.Name, e.Author)
		}
	}
}
