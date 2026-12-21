package tui

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

type fakeAssignees struct {
	mu       sync.Mutex
	offered  []app.Suggestion
	streamed []app.SuggestionUpdate
	err      error
	subjects []app.Subject
	queries  []string
	bounded  bool
}

func (f *fakeAssignees) Suggest(ctx context.Context, subject app.Subject, query string) <-chan app.SuggestionUpdate {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, f.bounded = ctx.Deadline()
	f.subjects = append(f.subjects, subject)
	f.queries = append(f.queries, query)
	if f.streamed != nil {
		return f.stillLoading()
	}
	updates := make(chan app.SuggestionUpdate, 1)
	updates <- app.SuggestionUpdate{All: f.offered, Err: f.err}
	close(updates)
	return updates
}

func (f *fakeAssignees) stillLoading() <-chan app.SuggestionUpdate {
	updates := make(chan app.SuggestionUpdate, len(f.streamed))
	for _, u := range f.streamed {
		updates <- u
	}
	return updates
}

func (f *fakeAssignees) stream(updates ...app.SuggestionUpdate) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.streamed = updates
}

func (f *fakeAssignees) offer(s []app.Suggestion) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.offered = s
}

func (f *fakeAssignees) lastSubject() app.Subject {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.subjects[len(f.subjects)-1]
}

type storeLists struct{ *fakeBackend }

func (s storeLists) All(context.Context) ([]domain.List, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]domain.List(nil), s.lists...), nil
}

// storeItems reads the items of every list of the fake backend, as the
// assignee read asks for them.
type storeItems struct{ itemAdapter }

func (s storeItems) ByLists(ctx context.Context, _ domain.ListScope, filter domain.ItemFilter) ([]domain.ListItems, error) {
	lists, _ := storeLists{s.fakeBackend}.All(ctx)
	entries := make([]domain.ListItems, len(lists))
	for i, l := range lists {
		items, err := s.ByList(ctx, l.ID, filter)
		if err != nil {
			return nil, err
		}
		entries[i] = domain.ListItems{ListID: l.ID, Items: items}
	}
	return entries, nil
}

type fixedOffers []app.Suggestion

func (f fixedOffers) Suggest(context.Context, app.Subject, string) <-chan app.Offer {
	offers := make(chan app.Offer, 1)
	offers <- app.Offer{Source: "plugin", Suggestions: f}
	close(offers)
	return offers
}

func assignDialogOf(t *testing.T, h *harness) *assignModal {
	t.Helper()
	dialog, ok := h.m.ov.modals.top().(*assignModal)
	if !ok {
		t.Fatalf("the top dialog is %T, want the assignee dialog", h.m.ov.modals.top())
	}
	return dialog
}

func TestAssign_ItemDialogOffersSuggestionsForTheItem(t *testing.T) {
	be := threeLists()
	be.assignees.offer(testSuggestions)
	h := newHarness(t, be, nil)
	h.keys("A")
	h.requireText("Build bot")
	subject := be.assignees.lastSubject()
	if subject.Item == nil || subject.Item.ID != be.items[0].ID || be.assignees.queries[0] != "" {
		t.Fatalf("asked for %+v with query %q, want the selected item and no query", subject, be.assignees.queries[0])
	}
	h.keys("down", "down", "enter")
	if got := be.items[0].Assignee; got != "ci:build" {
		t.Fatalf("assignee = %q, want the picked suggestion", got)
	}
}

func TestAssign_SuggestionsAreBoundedOnlyByTheirSources(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("A")
	if be.assignees.bounded {
		t.Fatal("the view put its own deadline on the suggestions; the plugins and the store bound their own calls")
	}
}

func TestAssign_ListDialogOffersSuggestionsForTheList(t *testing.T) {
	be := threeLists()
	be.assignees.offer(testSuggestions)
	h := newHarness(t, be, nil)
	h.keys("@")
	h.requireText("Write the report")
	if subject := be.assignees.lastSubject(); subject.List == nil || subject.List.ID != be.lists[0].ID {
		t.Fatalf("asked for %+v, want the focused list", subject)
	}
	h.keys("down", "enter")
	if got := be.lists[0].Assignee; got != "claude:abc" {
		t.Fatalf("assignee = %q, want the picked suggestion", got)
	}
}

func TestAssign_TypedTextStillWinsWithoutASelection(t *testing.T) {
	be := threeLists()
	be.assignees.offer(testSuggestions)
	be.items[0].Assignee = "alex"
	h := newHarness(t, be, nil)
	h.keys("A", "backspace", "backspace", "backspace", "backspace", "enter")
	if got := be.items[0].Assignee; got != "" {
		t.Fatalf("enter on an emptied field left %q, want the assignee cleared", got)
	}
	h.keys("A")
	h.typeText("robin")
	h.keys("enter")
	if got := be.items[0].Assignee; got != "robin" {
		t.Fatalf("assignee = %q, want the typed text", got)
	}
}

func TestAssign_MergesPluginSuggestionsWithTheStoreAssignees(t *testing.T) {
	be := threeLists()
	be.items[1].Assignee = "bob"
	be.lists[2].Assignee = "Bob"
	source := fixedOffers{{Assignee: "claude:abc", Label: "Write the report"}}
	assignees := app.NewAssignees(storeLists{be}, storeItems{itemAdapter{be}}, source, app.NewRecorder(nil, domain.Author{}, nil), discardLog())
	h := newHarnessWith(t, be, harnessOpts{assignees: assignees})
	h.keys("A")
	dialog := assignDialogOf(t, h)
	var names []string
	for _, s := range dialog.menu.matches {
		names = append(names, s.Assignee)
	}
	if len(names) != 2 || names[0] != "claude:abc" || !strings.EqualFold(names[1], "bob") {
		t.Fatalf("suggestions = %v, want the plugin's first and the store's de-duplicated", names)
	}
	h.typeText("bo")
	if h.contains("Write the report") || !strings.Contains(strings.ToLower(modalText(h)), "bob") {
		t.Fatalf("typing does not narrow the suggestions:\n%s", h.screen())
	}
}

func TestAssign_SuggestionsReachTheDialogAfterTyping(t *testing.T) {
	be := threeLists()
	be.assignees.offer(testSuggestions)
	h := newHarness(t, be, nil)
	_, load := h.m.Update(keyMsg("A"))
	h.typeText("bu")
	h.run(load)
	dialog := assignDialogOf(t, h)
	if dialog.prompt.input.Value() != "bu" {
		t.Fatalf("the late suggestions replaced the typed text with %q", dialog.prompt.input.Value())
	}
	if len(dialog.menu.matches) != 1 || dialog.menu.matches[0].Assignee != "ci:build" {
		t.Fatalf("matches = %+v, want them narrowed by the text typed before they arrived", dialog.menu.matches)
	}
	h.requireText("Build bot")
}

func TestAssign_LateSuggestionsForAClosedDialogAreDropped(t *testing.T) {
	be := threeLists()
	be.assignees.offer(testSuggestions)
	h := newHarness(t, be, nil)
	_, stale := h.m.Update(keyMsg("A"))
	closed := assignDialogOf(t, h)
	h.keys("esc")
	be.assignees.offer(nil)
	h.keys("@")
	be.assignees.offer(testSuggestions)
	h.run(stale)
	if len(closed.menu.all) != 0 {
		t.Fatalf("the closed dialog took the late suggestions: %+v", closed.menu.all)
	}
	if dialog := assignDialogOf(t, h); len(dialog.menu.all) != 0 {
		t.Fatalf("the list dialog got the item dialog's suggestions: %+v", dialog.menu.all)
	}
	if h.contains("Build bot") {
		t.Fatalf("stale suggestions are on screen:\n%s", h.screen())
	}
}

func TestAssign_FailedOrEmptySuggestionsLeaveThePlainInput(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{{"failed", errors.New("store unavailable")}, {"empty", nil}} {
		t.Run(tc.name, func(t *testing.T) {
			be := threeLists()
			be.items[0].Assignee = "sam"
			be.assignees.err = tc.err
			h := newHarness(t, be, nil)
			h.keys("A")
			want := plainAssignView(h.m.th.dialog(), "sam", h.m.w, h.m.h)
			if got := assignDialogOf(t, h).view(); got != want {
				t.Fatalf("the dialog differs from the field and buttons alone:\n%s\n%s", ansi.Strip(got), ansi.Strip(want))
			}
			h.keys("down", "tab", "backspace", "backspace", "backspace", "enter")
			if got := be.items[0].Assignee; got != "" {
				t.Fatalf("enter on an emptied field left %q", got)
			}
		})
	}
}

func TestAssign_FailedSuggestionsStillAssignTheTypedText(t *testing.T) {
	be := threeLists()
	be.assignees.err = errors.New("store unavailable")
	h := newHarness(t, be, nil)
	h.keys("A")
	h.typeText("alex")
	h.keys("enter")
	if got := be.items[0].Assignee; got != "alex" {
		t.Fatalf("assignee = %q", got)
	}
}

func TestSuggester_AStoreFailureKeepsWhatArrived(t *testing.T) {
	s := &suggester{menus: context.Background(), assignees: &fakeAssignees{offered: testSuggestions[:1], err: errors.New("store unavailable")}, log: discardLog()}
	menu := newSuggestionMenu(newTheme(themeDark, nil, cornersSquare), "")
	read, _ := s.load(app.Subject{}, menu)
	if next := s.deliver(read().(suggestionsMsg)); next == nil {
		t.Fatal("the feed stopped reading before its stream closed")
	}
	if len(menu.all) != 1 || menu.all[0] != testSuggestions[0] {
		t.Fatalf("menu = %+v, want the suggestions that arrived", menu.all)
	}
}

type streamedAssignees struct {
	updates chan app.SuggestionUpdate
	mu      sync.Mutex
	ctx     context.Context
}

func newStreamedAssignees() *streamedAssignees {
	return &streamedAssignees{updates: make(chan app.SuggestionUpdate, 4)}
}

func (s *streamedAssignees) Suggest(ctx context.Context, _ app.Subject, _ string) <-chan app.SuggestionUpdate {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ctx = ctx
	return s.updates
}

func (s *streamedAssignees) cancelled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ctx != nil && s.ctx.Err() != nil
}

func (h *harness) step(cmd tea.Cmd) tea.Cmd {
	h.t.Helper()
	if cmd == nil {
		h.t.Fatal("nothing left to read")
	}
	delivered := make(chan tea.Msg, 1)
	go func() { delivered <- cmd() }()
	select {
	case msg := <-delivered:
		_, next := h.m.Update(msg)
		return next
	case <-time.After(5 * time.Second):
		h.t.Fatal("the read never delivered")
		return nil
	}
}

func streamedHarness(t *testing.T, keys ...string) (*harness, *streamedAssignees, tea.Cmd) {
	t.Helper()
	source := newStreamedAssignees()
	h := newHarnessWith(t, threeLists(), harnessOpts{assignees: source})
	h.requireText("w1")
	h.keys(keys[:len(keys)-1]...)
	_, read := h.m.Update(keyMsg(keys[len(keys)-1]))
	if read == nil {
		t.Fatalf("pressing %v started no suggestion load:\n%s", keys, h.screen())
	}
	return h, source, read
}

func TestAssign_SuggestionsArriveWhileTheSourcesAnswer(t *testing.T) {
	h, source, read := streamedHarness(t, "A")
	source.updates <- app.SuggestionUpdate{All: []app.Suggestion{{Assignee: "sam"}}, Loading: true}
	read = h.step(read)
	if dialog := assignDialogOf(t, h); dialog.menu.rows() != 2 || !strings.Contains(modalText(h), "Loading…") || !strings.Contains(modalText(h), "sam") {
		t.Fatalf("dialog while loading:\n%s", modalText(h))
	}
	source.updates <- app.SuggestionUpdate{All: []app.Suggestion{{Assignee: "claude:abc", Label: "Write the report"}, {Assignee: "sam"}}}
	read = h.step(read)
	if text := modalText(h); strings.Contains(text, "Loading…") || !strings.Contains(text, "Write the report") {
		t.Fatalf("dialog once loaded:\n%s", text)
	}
	close(source.updates)
	if next := h.step(read); next != nil {
		t.Fatal("the feed keeps reading a closed stream")
	}
	if !source.cancelled() {
		t.Fatal("the finished feed did not release its context")
	}
}

func TestAssign_ClosingTheDialogStopsTheSourcesStillAnswering(t *testing.T) {
	h, source, read := streamedHarness(t, "A")
	source.updates <- app.SuggestionUpdate{All: []app.Suggestion{{Assignee: "sam"}}, Loading: true}
	read = h.step(read)
	dialog := assignDialogOf(t, h)
	h.keys("esc")
	if !source.cancelled() {
		t.Fatal("closing the dialog did not cancel the sources still answering")
	}
	source.updates <- app.SuggestionUpdate{All: testSuggestions}
	if next := h.step(read); next != nil {
		t.Fatal("the feed of a closed dialog keeps reading")
	}
	if len(dialog.menu.all) != 1 {
		t.Fatalf("the closed dialog took a late update: %+v", dialog.menu.all)
	}
}

func TestAssign_AClickOutsideTheDialogStopsTheSourcesStillAnswering(t *testing.T) {
	h, source, read := streamedHarness(t, "A")
	source.updates <- app.SuggestionUpdate{All: []app.Suggestion{{Assignee: "sam"}}, Loading: true}
	h.step(read)
	h.click(0, 0)
	if h.m.ov.modals.open() {
		t.Fatal("the click outside left the dialog open")
	}
	if !source.cancelled() {
		t.Fatal("closing the dialog with a click outside did not cancel the sources still answering")
	}
}

func TestAssign_TheSelectionStaysOnItsAssigneeAsRowsArrive(t *testing.T) {
	h, source, read := streamedHarness(t, "A")
	source.updates <- app.SuggestionUpdate{All: []app.Suggestion{{Assignee: "alex"}, {Assignee: "sam"}}, Loading: true}
	read = h.step(read)
	h.keys("down", "down")
	source.updates <- app.SuggestionUpdate{All: []app.Suggestion{{Assignee: "claude:abc"}, {Assignee: "alex"}, {Assignee: "sam"}}}
	h.step(read)
	h.keys("enter")
	if got := h.be.items[0].Assignee; got != "sam" {
		t.Fatalf("assignee = %q, want the suggestion selected before the new row arrived", got)
	}
}

func TestAssign_AClickAfterTheDialogShiftsUnderAStillPointerOnlyPoints(t *testing.T) {
	be := threeLists()
	h := newHarnessWith(t, be, harnessOpts{width: 120, height: 34})
	h.requireText("w1")
	h.keys("A")
	dialog := assignDialogOf(t, h)
	dialog.menu.update(app.SuggestionUpdate{All: []app.Suggestion{{Assignee: "alex"}, {Assignee: "sam"}}, Loading: true})
	h.m.refresh()
	before := h.m.modalRect()
	x, y := before.x+boxInsetX+3, before.y+boxInsetY+assignMenuFirstRow+1
	h.hoverAt(x, y)
	dialog.menu.update(app.SuggestionUpdate{All: dialog.menu.all})
	h.m.refresh()
	if after := h.m.modalRect(); after.y != before.y+1 {
		t.Fatalf("the dialog moved from row %d to %d; the case needs it one row lower", before.y, after.y)
	}
	h.click(x, y)
	if got := be.items[0].Assignee; got != "" || !h.m.ov.modals.open() {
		t.Fatalf("a click after the dialog shifted under the pointer assigned %q", got)
	}
	h.click(x, y)
	if got := be.items[0].Assignee; got != "alex" {
		t.Fatalf("the next click assigned %q, want alex, now under the pointer", got)
	}
}

func TestAssign_DialogFitsSmallTerminals(t *testing.T) {
	cases := []struct {
		w, h, rows int
		want       string
	}{
		{minScreenWidth, assignBaseHeight, 0, ""},
		{minScreenWidth, minScreenHeight, 1, "claude:abc"},
		{minScreenWidth, 12, 3, "claude:abc"},
		{60, 16, 4, "claude:abc"},
	}
	for _, tc := range cases {
		t.Run(itoa(tc.w)+"x"+itoa(tc.h), func(t *testing.T) {
			be := threeLists()
			be.assignees.offer(testSuggestions)
			h := newHarnessWith(t, be, harnessOpts{width: tc.w, height: tc.h})
			h.keys("A")
			dialog := assignDialogOf(t, h)
			if dialog.menu.rows() != tc.rows {
				t.Fatalf("menu rows = %d, want %d", dialog.menu.rows(), tc.rows)
			}
			view := dialog.view()
			if w, ht := textWidthMax(view), lineCount(view); w > tc.w || ht > tc.h {
				t.Fatalf("dialog is %dx%d in a %dx%d terminal:\n%s", w, ht, tc.w, tc.h, h.screen())
			}
			box := h.m.modalRect()
			if box.y < 0 || box.y+box.h > tc.h || box.x < 0 || box.x+box.w > tc.w {
				t.Fatalf("dialog spans %+v in a %dx%d terminal:\n%s", box, tc.w, tc.h, h.screen())
			}
			h.keys("down", "enter")
			if got := be.items[0].Assignee; got != tc.want {
				t.Fatalf("assignee = %q, want %q", got, tc.want)
			}
		})
	}
}
