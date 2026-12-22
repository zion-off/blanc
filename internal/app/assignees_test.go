package app_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"reflect"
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

type reportingSource struct {
	offers chan app.Offer
	calls  chan context.Context
}

func newReportingSource() reportingSource {
	return reportingSource{offers: make(chan app.Offer), calls: make(chan context.Context, 1)}
}

func (s reportingSource) Suggest(ctx context.Context, _ app.Subject, _ string) <-chan app.Offer {
	s.calls <- ctx
	return s.offers
}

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

func updateWhere(t *testing.T, updates <-chan app.SuggestionUpdate, wanted func(app.SuggestionUpdate) bool) app.SuggestionUpdate {
	t.Helper()
	timeout := time.After(10 * time.Second)
	for {
		select {
		case u := <-updates:
			if wanted(u) {
				return u
			}
		case <-timeout:
			t.Fatal("no update reached the wanted state")
			return app.SuggestionUpdate{}
		}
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

func storeWith(assignees ...string) (allListsFunc, byListsFunc) {
	lists := allListsFunc(func(context.Context) ([]domain.List, error) { return []domain.List{{ID: 1}}, nil })
	items := byListsFunc(func(context.Context, domain.ListScope, domain.ItemFilter) ([]domain.ListItems, error) {
		found := make([]domain.Item, len(assignees))
		for i, a := range assignees {
			found[i] = domain.Item{Assignee: a}
		}
		return []domain.ListItems{{ListID: 1, Items: found}}, nil
	})
	return lists, items
}

func newTestAssignees(lists allListsFunc, items byListsFunc, source app.SuggestionSource, log *slog.Logger) *app.Assignees {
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
	item, _ := addOne(ctx, svc, work.ID, domain.ItemDraft{Title: "a", Assignee: "sam"}, domain.PlaceBottom())
	addOne(ctx, svc, home.ID, domain.ItemDraft{Title: "b", Assignee: "alex"}, domain.PlaceBottom())
	addOne(ctx, svc, home.ID, domain.ItemDraft{Title: "c", Assignee: "zoe"}, domain.PlaceBottom())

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
	addOne(ctx, svc, list.ID, domain.ItemDraft{Title: "a", Assignee: "sam"}, domain.PlaceBottom())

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

type byListsFunc func(ctx context.Context, scope domain.ListScope, filter domain.ItemFilter) ([]domain.ListItems, error)

func (f byListsFunc) ByLists(ctx context.Context, scope domain.ListScope, filter domain.ItemFilter) ([]domain.ListItems, error) {
	return f(ctx, scope, filter)
}

var noItems = byListsFunc(func(context.Context, domain.ListScope, domain.ItemFilter) ([]domain.ListItems, error) {
	return nil, nil
})

func TestAssignees_ReadsTheListsAndEveryListsItemsAtOnce(t *testing.T) {
	arrived := make(chan string, 2)
	release := make(chan struct{})
	lists := allListsFunc(func(context.Context) ([]domain.List, error) {
		arrived <- "lists"
		<-release
		return []domain.List{{ID: 1, Assignee: "lead"}, {ID: 2, Archived: true}}, nil
	})
	var scopes []domain.ListScope
	items := byListsFunc(func(_ context.Context, scope domain.ListScope, _ domain.ItemFilter) ([]domain.ListItems, error) {
		scopes = append(scopes, scope)
		arrived <- "items"
		<-release
		return []domain.ListItems{
			{ListID: 1, Items: []domain.Item{{Assignee: "owner-1"}}},
			{ListID: 2, Items: []domain.Item{{Assignee: "owner-2"}}},
		}, nil
	})
	assignees := newTestAssignees(lists, items, &fakeSource{}, discardLog())

	updates := assignees.Suggest(context.Background(), app.Subject{}, "")
	timeout := time.After(5 * time.Second)
	for range 2 {
		select {
		case <-arrived:
		case <-timeout:
			t.Fatal("the lists and the items were read one after the other; both reads must be in flight at once")
		}
	}
	close(release)
	want := []string{"lead", "owner-1", "owner-2"}
	if got := assigneesOf(finalUpdate(t, updates).All); !slices.Equal(got, want) {
		t.Errorf("suggestions = %v, want %v", got, want)
	}
	if want := []domain.ListScope{{AllLists: true, IncludeArchived: true}}; !reflect.DeepEqual(scopes, want) {
		t.Errorf("item reads = %+v, want one read of every list, archived ones too", scopes)
	}
}

func TestAssignees_AFailedReadKeepsTheNamesOfTheOther(t *testing.T) {
	lists := allListsFunc(func(context.Context) ([]domain.List, error) { return []domain.List{{ID: 1, Assignee: "lead"}}, nil })
	items := byListsFunc(func(context.Context, domain.ListScope, domain.ItemFilter) ([]domain.ListItems, error) {
		return nil, errors.New("backend exited")
	})
	final := finalUpdate(t, newTestAssignees(lists, items, &fakeSource{}, discardLog()).Suggest(context.Background(), app.Subject{}, ""))
	if final.Err == nil || !slices.Equal(assigneesOf(final.All), []string{"lead"}) {
		t.Errorf("final update = %+v, want the list's assignee and the item read's error", final)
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
	assignees := newTestAssignees(lists, noItems, &fakeSource{}, discardLog())
	if final := finalUpdate(t, assignees.Suggest(context.Background(), app.Subject{}, "")); final.Err != nil {
		t.Fatal(final.Err)
	}
	if left <= 9*time.Second || left > 10*time.Second {
		t.Errorf("the store read had %v left, want its own 10s", left)
	}
}

func TestAssignees_AStoreFailureEndsInTheLastUpdateAndKeepsThePluginRows(t *testing.T) {
	lists := allListsFunc(func(context.Context) ([]domain.List, error) { return []domain.List{{ID: 1}, {ID: 2}}, nil })
	items := byListsFunc(func(context.Context, domain.ListScope, domain.ItemFilter) ([]domain.ListItems, error) {
		return nil, errors.New("backend exited")
	})
	logs := &lockedBuffer{}
	source := &fakeSource{offers: []app.Offer{offerOf("ci", 0, "ci:build")}}
	assignees := newTestAssignees(lists, items, source, slog.New(slog.NewTextHandler(logs, nil)))
	got := receiveUpdates(t, assignees.Suggest(context.Background(), app.Subject{}, ""))
	if len(got) != 1 {
		t.Fatalf("updates = %+v, want one", got)
	}
	if final := got[0]; final.Err == nil || final.Loading || !slices.Equal(assigneesOf(final.All), []string{"ci:build"}) {
		t.Errorf("final update = %+v, want the plugin's rows and the read error", final)
	}
	if !strings.Contains(logs.String(), `level=ERROR msg="suggest assignees failed"`) || !strings.Contains(logs.String(), "backend exited") {
		t.Errorf("the store failure is not logged: %s", logs)
	}
}

func TestAssignees_AStoreFailureIsReportedOnlyOnTheLastUpdate(t *testing.T) {
	lists := allListsFunc(func(context.Context) ([]domain.List, error) { return nil, errors.New("backend exited") })
	source := chanSource(make(chan app.Offer, 1))
	assignees := newTestAssignees(lists, noItems, source, discardLog())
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
	assignees := newTestAssignees(lists, noItems, &fakeSource{}, slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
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
	for _, want := range []string{"pending_at_grace=[]", "pending_at_cancel=[(store)]"} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("cancel log lacks %q: %s", want, logs)
		}
	}
}

func TestAssignees_SourcesAnsweringWithinTheGraceGiveASingleUpdate(t *testing.T) {
	lists, items := storeWith("sam")
	source := chanSource(make(chan app.Offer, 2))
	assignees := newTestAssignees(lists, items, source, discardLog())
	updates := assignees.Suggest(context.Background(), app.Subject{}, "")
	source <- offerOf("late", 1, "late:b")
	time.Sleep(50 * time.Millisecond)
	source <- offerOf("early", 0, "early:a")
	close(source)
	got := receiveUpdates(t, updates)
	if len(got) != 1 {
		t.Fatalf("updates = %+v, want one when every source answers within the grace", got)
	}
	if want := []string{"early:a", "late:b", "sam"}; got[0].Loading || !slices.Equal(assigneesOf(got[0].All), want) {
		t.Errorf("update = %+v, want %v without loading", got[0], want)
	}
}

func TestAssignees_ASlowSourceShowsLoadingAtTheGraceAndThenItsRows(t *testing.T) {
	lists, items := storeWith("sam")
	source := chanSource(make(chan app.Offer, 2))
	logs := &lockedBuffer{}
	assignees := newTestAssignees(lists, items, source, slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	updates := assignees.Suggest(context.Background(), app.Subject{}, "")
	source <- offerOf("fast", 1, "fast:b")
	go func() {
		time.Sleep(400 * time.Millisecond)
		source <- offerOf("slow", 0, "slow:a")
		close(source)
	}()
	got := receiveUpdates(t, updates)
	if len(got) < 2 {
		t.Fatalf("updates = %+v, want one at the grace and more as the slow source answers", got)
	}
	first, last := got[0], got[len(got)-1]
	if first.at < 100*time.Millisecond || first.at > 350*time.Millisecond || !first.Loading {
		t.Errorf("first update came after %v loading=%t, want a loading update at about 150ms", first.at, first.Loading)
	}
	if want := []string{"fast:b", "sam"}; !slices.Equal(assigneesOf(first.All), want) {
		t.Errorf("first update = %v, want what had answered: %v", assigneesOf(first.All), want)
	}
	for _, u := range got[:len(got)-1] {
		if !u.Loading {
			t.Errorf("update %+v before the last one is not loading", u)
		}
	}
	if want := []string{"slow:a", "fast:b", "sam"}; last.Loading || last.Err != nil || !slices.Equal(assigneesOf(last.All), want) {
		t.Errorf("last update = %+v, want %v in plugin order without loading", last, want)
	}
	line := ""
	for _, l := range strings.Split(logs.String(), "\n") {
		if strings.Contains(l, `msg="assignee suggestions streamed"`) {
			line = l
		}
	}
	for _, want := range []string{"offered=2", "merged=3", "updates=" + strconv.Itoa(len(got)), "first_update=", "took=", "pending_at_grace=[slow]"} {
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
	source <- offerOf("slow", 0)
	close(source)
	if got := receiveUpdates(t, updates); len(got) != 0 {
		t.Errorf("updates after the cancel = %+v", got)
	}
	line := logs.String()
	if !strings.Contains(line, `msg="assignee suggestions cancelled"`) || strings.Contains(line, "level=ERROR") {
		t.Errorf("log = %s, want the cancel at debug level and no error", logs)
	}
	for _, want := range []string{"updates=1", "pending_at_grace=[slow]", "pending_at_cancel=[slow]"} {
		if !strings.Contains(line, want) {
			t.Errorf("cancel log lacks %q: %s", want, line)
		}
	}
}

func TestAssignees_ACancelBeforeTheGraceNamesNoSourcePendingAtTheGrace(t *testing.T) {
	lists, items := storeWith("sam")
	source := chanSource(make(chan app.Offer))
	logs := &lockedBuffer{}
	assignees := newTestAssignees(lists, items, source, slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	ctx, cancel := context.WithCancel(context.Background())
	updates := assignees.Suggest(ctx, app.Subject{}, "")
	time.Sleep(20 * time.Millisecond)
	cancel()
	go func() {
		source <- offerOf("slow", 0)
		close(source)
	}()
	if got := receiveUpdates(t, updates); len(got) != 0 {
		t.Errorf("updates = %+v, want none before the grace", got)
	}
	for _, want := range []string{"updates=0", "pending_at_grace=[]", "pending_at_cancel=[slow]"} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("cancel log lacks %q: %s", want, logs)
		}
	}
}

func TestAssignees_AStoreReadPendingAtTheGraceIsNamed(t *testing.T) {
	release := make(chan struct{})
	lists := allListsFunc(func(ctx context.Context) ([]domain.List, error) {
		<-ctx.Done()
		<-release
		return nil, ctx.Err()
	})
	logs := &lockedBuffer{}
	assignees := newTestAssignees(lists, noItems, &fakeSource{}, slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	ctx, cancel := context.WithCancel(context.Background())
	updates := assignees.Suggest(ctx, app.Subject{}, "")
	if first := nextUpdate(t, updates); !first.Loading {
		t.Fatalf("first update = %+v, want loading while the store reads", first)
	}
	cancel()
	close(release)
	receiveUpdates(t, updates)
	for _, want := range []string{"pending_at_grace=[(store)]", "pending_at_cancel=[(store)]"} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("cancel log lacks %q: %s", want, logs)
		}
	}
}

func TestAssignees_TheStoreIsNamedApartFromAnyPlugin(t *testing.T) {
	lists := allListsFunc(func(context.Context) ([]domain.List, error) {
		time.Sleep(300 * time.Millisecond)
		return nil, nil
	})
	logs := &lockedBuffer{}
	source := &fakeSource{offers: []app.Offer{offerOf("store", 0, "store:x")}}
	assignees := newTestAssignees(lists, noItems, source, slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	finalUpdate(t, assignees.Suggest(context.Background(), app.Subject{}, ""))
	if !strings.Contains(logs.String(), "pending_at_grace=[(store)]") {
		t.Errorf("a slow store read is not named apart from a plugin called store: %s", logs)
	}
}

func TestAssignees_LoadingCarriesTheNewestReportOfAPluginStillAnswering(t *testing.T) {
	lists, items := storeWith("sam")
	source := newReportingSource()
	updates := newTestAssignees(lists, items, source, discardLog()).Suggest(context.Background(), app.Subject{}, "")
	ctx := <-source.calls
	claude, codex := app.Report{Source: "claude", Text: "Looking up sessions"}, app.Report{Source: "codex", Text: "Reading"}
	app.ReportProgress(ctx, claude)
	if u := updateWhere(t, updates, func(u app.SuggestionUpdate) bool { return u.Progress == claude }); !u.Loading {
		t.Fatalf("update with claude's report = %+v, want loading", u)
	}
	app.ReportProgress(ctx, codex)
	updateWhere(t, updates, func(u app.SuggestionUpdate) bool { return u.Progress == codex })
	source.offers <- offerOf("codex", 1, "codex:a")
	answered := updateWhere(t, updates, func(u app.SuggestionUpdate) bool { return slices.Contains(assigneesOf(u.All), "codex:a") })
	if !answered.Loading || answered.Progress != claude {
		t.Fatalf("update after codex answered = %+v, want claude's report, the newest of a plugin still answering", answered)
	}
	source.offers <- offerOf("claude", 0, "claude:b")
	close(source.offers)
	if last := finalUpdate(t, updates); last.Progress != (app.Report{}) {
		t.Errorf("last update = %+v, want no report once every plugin has answered", last)
	}
}

func TestAssignees_TheMostRecentlyActiveComeFirstWhereverTheyWereOffered(t *testing.T) {
	at := func(minute int) time.Time { return time.Date(2026, 1, 1, 0, minute, 0, 0, time.UTC) }
	by := func(name string) domain.Author {
		author, err := domain.ParseAuthor(name)
		if err != nil {
			t.Fatal(err)
		}
		return author
	}
	lists := allListsFunc(func(context.Context) ([]domain.List, error) {
		return []domain.List{{ID: 1, Assignee: "zoe", Authorship: domain.Authorship{CreatedBy: by("CI:old"), UpdatedBy: by("zoe")}, CreatedAt: at(1), UpdatedAt: at(4)}}, nil
	})
	items := byListsFunc(func(context.Context, domain.ListScope, domain.ItemFilter) ([]domain.ListItems, error) {
		return []domain.ListItems{{ListID: 1, Items: []domain.Item{
			{Assignee: "alex", Authorship: domain.Authorship{CreatedBy: by("ci:busy"), UpdatedBy: by("ci:busy")}, CreatedAt: at(2), UpdatedAt: at(9)},
			{Assignee: "bob"},
		}}}, nil
	})
	source := &fakeSource{offers: []app.Offer{{Source: "ci", Suggestions: []app.Suggestion{{Assignee: "ci:idle"}, {Assignee: "ci:old"}, {Assignee: "ci:busy"}}}}}
	final := finalUpdate(t, newTestAssignees(lists, items, source, discardLog()).Suggest(context.Background(), app.Subject{}, ""))
	want := []string{"ci:busy", "zoe", "ci:old", "ci:idle", "alex", "bob"}
	if got := assigneesOf(final.All); !slices.Equal(got, want) {
		t.Errorf("suggestions = %v, want %v", got, want)
	}
}
