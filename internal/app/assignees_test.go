package app_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

type fakeSource struct {
	offers  []app.Offer
	subject app.Subject
	query   string
}

func (f *fakeSource) Suggest(_ context.Context, subject app.Subject, query string) <-chan app.Offer {
	f.subject, f.query = subject, query
	offers := make(chan app.Offer, len(f.offers))
	for _, o := range f.offers {
		offers <- o
	}
	close(offers)
	return offers
}

func assigneesOf(suggestions []app.Suggestion) []string {
	names := make([]string, len(suggestions))
	for i, s := range suggestions {
		names[i] = s.Assignee
	}
	return names
}

func TestAssignees_MergesTheSourceWithTheAssigneesInTheStore(t *testing.T) {
	ctx := context.Background()
	source := &fakeSource{offers: []app.Offer{
		{Source: "people", Position: 1, Suggestions: []app.Suggestion{{Assignee: "Sam", Label: "Sam from the source"}}},
		{Source: "ci", Position: 0, Suggestions: []app.Suggestion{{Assignee: "ci:build", Label: "Build bot", Detail: "idle"}}},
	}}
	svc, _ := newObservedServices(t, app.WithSuggestionSource(source))
	work, _ := svc.Lists.Create(ctx, "Work", "zoe")
	home, _ := svc.Lists.Create(ctx, "Home", "")
	item, _ := svc.Items.Add(ctx, work.ID, domain.ItemDraft{Title: "a", Assignee: "sam"}, domain.PlaceBottom())
	svc.Items.Add(ctx, home.ID, domain.ItemDraft{Title: "b", Assignee: "alex"}, domain.PlaceBottom())
	svc.Items.Add(ctx, home.ID, domain.ItemDraft{Title: "c", Assignee: "zoe"}, domain.PlaceBottom())

	got, err := svc.Assignees.Suggest(ctx, app.ItemSubject(item), "s")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"ci:build", "Sam", "alex", "zoe"}; !slices.Equal(assigneesOf(got), want) {
		t.Errorf("suggestions = %v, want the source's first in plugin order, then the store's sorted and without case duplicates: %v", assigneesOf(got), want)
	}
	if got[1].Label != "Sam from the source" || got[0].Detail != "idle" {
		t.Errorf("the source's label and detail were lost: %+v", got)
	}
	if source.subject.Item == nil || source.subject.Item.ID != item.ID || source.query != "s" {
		t.Errorf("source asked with %+v, %q", source.subject, source.query)
	}
}

func TestAssignees_WithoutASourceSuggestsTheStoresAssignees(t *testing.T) {
	ctx := context.Background()
	svc, _ := newObservedServices(t)
	list, _ := svc.Lists.Create(ctx, "Work", "")
	svc.Items.Add(ctx, list.ID, domain.ItemDraft{Title: "a", Assignee: "sam"}, domain.PlaceBottom())

	got, err := svc.Assignees.Suggest(ctx, app.ListSubject(list), "")
	if err != nil || !slices.Equal(assigneesOf(got), []string{"sam"}) {
		t.Errorf("suggestions = %+v, %v", got, err)
	}
}

func TestMatchSuggestions_FiltersByAssigneeOrLabelWithPrefixesFirst(t *testing.T) {
	all := []app.Suggestion{
		{Assignee: "claude:abc", Label: "Refactor session"},
		{Assignee: "ci:build", Label: "Build bot"},
		{Assignee: "Bob"},
		{Assignee: "ci:docs"},
	}
	cases := map[string][]string{
		"":     {"claude:abc", "ci:build", "Bob", "ci:docs"},
		"  ":   {"claude:abc", "ci:build", "Bob", "ci:docs"},
		"b":    {"ci:build", "Bob", "claude:abc"},
		"CI:":  {"ci:build", "ci:docs"},
		"doc":  {"ci:docs"},
		"none": nil,
	}
	for text, want := range cases {
		if got := assigneesOf(app.MatchSuggestions(all, text)); !slices.Equal(got, want) {
			t.Errorf("MatchSuggestions(%q) = %v, want %v", text, got, want)
		}
	}
}

func TestSubject_Assignee(t *testing.T) {
	if got := app.ItemSubject(domain.Item{Assignee: "ci:build"}).Assignee(); got != "ci:build" {
		t.Errorf("item subject assignee = %q", got)
	}
	if got := app.ListSubject(domain.List{Assignee: "sam"}).Assignee(); got != "sam" {
		t.Errorf("list subject assignee = %q", got)
	}
	if got := (app.Subject{}).Assignee(); got != "" {
		t.Errorf("empty subject assignee = %q", got)
	}
}

type allListsFunc func(ctx context.Context) ([]domain.List, error)

func (f allListsFunc) All(ctx context.Context) ([]domain.List, error) { return f(ctx) }

type byListFunc func(ctx context.Context, listID int64, filter domain.ItemFilter) ([]domain.Item, error)

func (f byListFunc) ByList(ctx context.Context, listID int64, filter domain.ItemFilter) ([]domain.Item, error) {
	return f(ctx, listID, filter)
}

func TestAssignees_ReadsTheListsConcurrently(t *testing.T) {
	const lists = 4
	all := make([]domain.List, lists)
	for i := range all {
		all[i] = domain.List{ID: int64(i + 1)}
	}
	arrived := make(chan struct{}, lists)
	release := make(chan struct{})
	items := byListFunc(func(_ context.Context, listID int64, _ domain.ItemFilter) ([]domain.Item, error) {
		arrived <- struct{}{}
		<-release
		return []domain.Item{{Assignee: fmt.Sprintf("owner-%d", listID)}}, nil
	})
	rec := app.NewRecorder(app.SystemClock{}, domain.UserAuthor, nil)
	assignees := app.NewAssignees(allListsFunc(func(context.Context) ([]domain.List, error) { return all, nil }), items, &fakeSource{}, rec, slog.New(slog.NewTextHandler(io.Discard, nil)))

	done := make(chan []app.Suggestion, 1)
	go func() {
		got, _ := assignees.Suggest(context.Background(), app.Subject{}, "")
		done <- got
	}()
	timeout := time.After(5 * time.Second)
	for range lists {
		select {
		case <-arrived:
		case <-timeout:
			t.Fatal("the lists were read one after another; every read must be in flight at once")
		}
	}
	close(release)
	want := []string{"owner-1", "owner-2", "owner-3", "owner-4"}
	if got := assigneesOf(<-done); !slices.Equal(got, want) {
		t.Errorf("suggestions = %v, want %v", got, want)
	}
}

func TestAssignees_TheStoreReadHasItsOwnDeadline(t *testing.T) {
	var left time.Duration
	lists := allListsFunc(func(ctx context.Context) ([]domain.List, error) {
		d, ok := ctx.Deadline()
		if ok {
			left = time.Until(d)
		}
		return nil, nil
	})
	rec := app.NewRecorder(app.SystemClock{}, domain.UserAuthor, nil)
	assignees := app.NewAssignees(lists, byListFunc(nil), &fakeSource{}, rec, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if _, err := assignees.Suggest(context.Background(), app.Subject{}, ""); err != nil {
		t.Fatal(err)
	}
	if left <= 9*time.Second || left > 10*time.Second {
		t.Errorf("the store read had %v left, want its own 10s", left)
	}
}

func TestAssignees_AFailedListReadFailsTheSuggestions(t *testing.T) {
	ctx := context.Background()
	lists := allListsFunc(func(context.Context) ([]domain.List, error) { return []domain.List{{ID: 1}, {ID: 2}}, nil })
	items := byListFunc(func(_ context.Context, listID int64, _ domain.ItemFilter) ([]domain.Item, error) {
		if listID == 2 {
			return nil, errors.New("backend exited")
		}
		return nil, nil
	})
	rec := app.NewRecorder(app.SystemClock{}, domain.UserAuthor, nil)
	assignees := app.NewAssignees(lists, items, &fakeSource{}, rec, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if got, err := assignees.Suggest(ctx, app.Subject{}, ""); err == nil {
		t.Errorf("Suggest = %v, nil; want the read error", got)
	}
}
