package app_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strconv"
	"strings"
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

type chanSource chan app.Offer

func (c chanSource) Suggest(context.Context, app.Subject, string) <-chan app.Offer { return c }

type stamped struct {
	app.SuggestionUpdate
	at time.Duration
}

func receiveUpdates(t *testing.T, updates <-chan app.SuggestionUpdate) []stamped {
	t.Helper()
	started := time.Now()
	var got []stamped
	timeout := time.After(10 * time.Second)
	for {
		select {
		case u, ok := <-updates:
			if !ok {
				return got
			}
			got = append(got, stamped{SuggestionUpdate: u, at: time.Since(started)})
		case <-timeout:
			t.Fatalf("the updates never closed; received %+v", got)
		}
	}
}

func nextUpdate(t *testing.T, updates <-chan app.SuggestionUpdate) app.SuggestionUpdate {
	t.Helper()
	select {
	case u := <-updates:
		return u
	case <-time.After(10 * time.Second):
		t.Fatal("no update arrived")
		return app.SuggestionUpdate{}
	}
}

func finalUpdate(t *testing.T, updates <-chan app.SuggestionUpdate) app.SuggestionUpdate {
	t.Helper()
	got := receiveUpdates(t, updates)
	if len(got) == 0 {
		t.Fatal("the stream closed without an update")
	}
	last := got[len(got)-1]
	if last.Loading {
		t.Fatalf("the last update is still loading: %+v", last)
	}
	return last.SuggestionUpdate
}

func storeWith(assignees ...string) (allListsFunc, byListFunc) {
	lists := allListsFunc(func(context.Context) ([]domain.List, error) { return []domain.List{{ID: 1}}, nil })
	items := byListFunc(func(context.Context, int64, domain.ItemFilter) ([]domain.Item, error) {
		found := make([]domain.Item, len(assignees))
		for i, a := range assignees {
			found[i] = domain.Item{Assignee: a}
		}
		return found, nil
	})
	return lists, items
}

func newTestAssignees(lists allListsFunc, items byListFunc, source app.SuggestionSource, log *slog.Logger) *app.Assignees {
	return app.NewAssignees(lists, items, source, app.NewRecorder(app.SystemClock{}, domain.UserAuthor, nil), log)
}

func discardLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func offerOf(source string, position int, assignees ...string) app.Offer {
	o := app.Offer{Source: source, Position: position}
	for _, a := range assignees {
		o.Suggestions = append(o.Suggestions, app.Suggestion{Assignee: a})
	}
	return o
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

	final := finalUpdate(t, svc.Assignees.Suggest(ctx, app.ItemSubject(item), "s"))
	got := final.All
	if final.Err != nil {
		t.Fatal(final.Err)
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

	final := finalUpdate(t, svc.Assignees.Suggest(ctx, app.ListSubject(list), ""))
	if final.Err != nil || !slices.Equal(assigneesOf(final.All), []string{"sam"}) {
		t.Errorf("final update = %+v", final)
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
	assignees := newTestAssignees(allListsFunc(func(context.Context) ([]domain.List, error) { return all, nil }), items, &fakeSource{}, discardLog())

	updates := assignees.Suggest(context.Background(), app.Subject{}, "")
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
	if got := assigneesOf(finalUpdate(t, updates).All); !slices.Equal(got, want) {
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
	assignees := newTestAssignees(lists, byListFunc(nil), &fakeSource{}, discardLog())
	if final := finalUpdate(t, assignees.Suggest(context.Background(), app.Subject{}, "")); final.Err != nil {
		t.Fatal(final.Err)
	}
	if left <= 9*time.Second || left > 10*time.Second {
		t.Errorf("the store read had %v left, want its own 10s", left)
	}
}

func TestAssignees_AStoreFailureEndsInTheLastUpdateAndKeepsThePluginRows(t *testing.T) {
	lists := allListsFunc(func(context.Context) ([]domain.List, error) { return []domain.List{{ID: 1}, {ID: 2}}, nil })
	items := byListFunc(func(_ context.Context, listID int64, _ domain.ItemFilter) ([]domain.Item, error) {
		if listID == 2 {
			return nil, errors.New("backend exited")
		}
		return nil, nil
	})
	logs := &lockedBuffer{}
	source := &fakeSource{offers: []app.Offer{offerOf("ci", 0, "ci:build")}}
	assignees := newTestAssignees(lists, items, source, slog.New(slog.NewTextHandler(logs, nil)))
	if final := finalUpdate(t, assignees.Suggest(context.Background(), app.Subject{}, "")); final.Err == nil || final.Loading || !slices.Equal(assigneesOf(final.All), []string{"ci:build"}) {
		t.Errorf("final update = %+v, want the plugin's rows and the read error", final)
	}
	if !strings.Contains(logs.String(), `level=ERROR msg="suggest assignees failed"`) || !strings.Contains(logs.String(), "backend exited") {
		t.Errorf("the store failure is not logged: %s", logs)
	}
}

func TestAssignees_AStoreFailureIsReportedOnlyOnTheLastUpdate(t *testing.T) {
	lists := allListsFunc(func(context.Context) ([]domain.List, error) { return nil, errors.New("backend exited") })
	source := chanSource(make(chan app.Offer, 1))
	assignees := newTestAssignees(lists, byListFunc(nil), source, discardLog())
	updates := assignees.Suggest(context.Background(), app.Subject{}, "")
	go func() {
		time.Sleep(300 * time.Millisecond)
		source <- offerOf("ci", 0, "ci:build")
		close(source)
	}()
	got := receiveUpdates(t, updates)
	if len(got) < 2 {
		t.Fatalf("updates = %+v, want a loading update before the plugin answers", got)
	}
	for _, u := range got[:len(got)-1] {
		if u.Err != nil {
			t.Errorf("update %+v carries the error before the last one", u)
		}
	}
	if last := got[len(got)-1]; last.Err == nil || last.Loading || !slices.Equal(assigneesOf(last.All), []string{"ci:build"}) {
		t.Errorf("last update = %+v, want the plugin's rows and the read error", last)
	}
}

func TestAssignees_CancellingWaitsForTheStoreReadAndLogsNoError(t *testing.T) {
	reading := make(chan struct{})
	release := make(chan struct{})
	lists := allListsFunc(func(ctx context.Context) ([]domain.List, error) {
		close(reading)
		<-ctx.Done()
		<-release
		return nil, ctx.Err()
	})
	logs := &lockedBuffer{}
	assignees := newTestAssignees(lists, byListFunc(nil), &fakeSource{}, slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	ctx, cancel := context.WithCancel(context.Background())
	updates := assignees.Suggest(ctx, app.Subject{}, "")
	select {
	case <-reading:
	case <-time.After(10 * time.Second):
		t.Fatal("the store read never started")
	}
	cancel()
	time.Sleep(50 * time.Millisecond)
	select {
	case u, ok := <-updates:
		t.Fatalf("the stream sent %+v (open %t) while the store read was still running", u, ok)
	default:
	}
	close(release)
	receiveUpdates(t, updates)
	if strings.Contains(logs.String(), "level=ERROR") || !strings.Contains(logs.String(), `msg="assignee suggestions cancelled"`) {
		t.Errorf("log = %s, want the cancel at debug level and no error for the read it cut short", logs)
	}
}

func TestAssignees_EachArrivalUpdatesTheWholeListInPluginOrder(t *testing.T) {
	lists, items := storeWith("sam")
	source := chanSource(make(chan app.Offer, 2))
	logs := &lockedBuffer{}
	assignees := newTestAssignees(lists, items, source, slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	updates := assignees.Suggest(context.Background(), app.Subject{}, "")
	source <- offerOf("fast", 1, "fast:b")
	go func() {
		time.Sleep(100 * time.Millisecond)
		source <- offerOf("slow", 0, "slow:a")
		close(source)
	}()
	got := receiveUpdates(t, updates)
	sawFast := false
	for _, u := range got[:len(got)-1] {
		if !u.Loading {
			t.Errorf("update %+v before the last one is not loading", u)
		}
		sawFast = sawFast || slices.Equal(assigneesOf(u.All), []string{"fast:b", "sam"})
	}
	if !sawFast {
		t.Errorf("updates = %+v, want the fast source's rows before the slow one answers", got)
	}
	last := got[len(got)-1]
	if want := []string{"slow:a", "fast:b", "sam"}; last.Loading || last.Err != nil || !slices.Equal(assigneesOf(last.All), want) {
		t.Errorf("last update = %+v, want %v in plugin order without loading", last, want)
	}
	line := ""
	for _, l := range strings.Split(logs.String(), "\n") {
		if strings.Contains(l, `msg="assignee suggestions streamed"`) {
			line = l
		}
	}
	for _, want := range []string{"offered=2", "merged=3", "updates=" + strconv.Itoa(len(got)), "first_update=", "took="} {
		if !strings.Contains(line, want) {
			t.Errorf("stream log lacks %q: %q", want, line)
		}
	}
}

func TestAssignees_CancellingClosesTheStreamOnceItsSourcesHaveEnded(t *testing.T) {
	lists, items := storeWith("sam")
	source := chanSource(make(chan app.Offer))
	logs := &lockedBuffer{}
	assignees := newTestAssignees(lists, items, source, slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	ctx, cancel := context.WithCancel(context.Background())
	updates := assignees.Suggest(ctx, app.Subject{}, "")
	if first := nextUpdate(t, updates); !first.Loading {
		t.Fatalf("first update = %+v, want loading while the source is silent", first)
	}
	cancel()
	time.Sleep(50 * time.Millisecond)
	select {
	case u, ok := <-updates:
		t.Fatalf("the stream sent %+v (open %t) while its source was still running", u, ok)
	default:
	}
	close(source)
	if got := receiveUpdates(t, updates); len(got) != 0 {
		t.Errorf("updates after the cancel = %+v", got)
	}
	if !strings.Contains(logs.String(), `msg="assignee suggestions cancelled"`) || strings.Contains(logs.String(), "level=ERROR") {
		t.Errorf("log = %s, want the cancel at debug level and no error", logs)
	}
}
