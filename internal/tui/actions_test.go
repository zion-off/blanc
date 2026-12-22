package tui

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charmbracelet/x/ansi"

	"github.com/zion-off/blanc/internal/app"
)

type actionRun struct {
	subject app.Subject
	req     app.RunRequest
}

type fakeActions struct {
	mu           sync.Mutex
	offered      []app.Action
	listErr      error
	listGate     chan struct{}
	listProgress []app.Report
	runProgress  []app.Report
	cancelled    int
	message      string
	runErr       error
	gate         chan struct{}
	subjects     []app.Subject
	runs         []actionRun
	bounded      bool
	listCtx      context.Context
}

func (f *fakeActions) Offers(assignee string) bool { return strings.HasPrefix(assignee, "claude:") }

func (f *fakeActions) Actions(ctx context.Context, subject app.Subject) ([]app.Action, error) {
	f.mu.Lock()
	f.subjects = append(f.subjects, subject)
	_, f.bounded = ctx.Deadline()
	f.listCtx = ctx
	gate, progress := f.listGate, f.listProgress
	f.mu.Unlock()
	for _, r := range progress {
		app.ReportProgress(ctx, r)
	}
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			f.mu.Lock()
			f.cancelled++
			f.mu.Unlock()
			return nil, ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.offered, f.listErr
}

func (f *fakeActions) cancelledWithin(d time.Duration) bool {
	deadline := time.Now().Add(d)
	for {
		f.mu.Lock()
		cancelled := f.cancelled
		f.mu.Unlock()
		if cancelled > 0 || time.Now().After(deadline) {
			return cancelled == 1
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (f *fakeActions) Run(ctx context.Context, subject app.Subject, req app.RunRequest) (string, error) {
	f.mu.Lock()
	gate := f.gate
	f.runs = append(f.runs, actionRun{subject: subject, req: req})
	message, err, progress := f.message, f.runErr, f.runProgress
	f.mu.Unlock()
	for _, r := range progress {
		app.ReportProgress(ctx, r)
	}
	if gate != nil {
		<-gate
	}
	return message, err
}

func (f *fakeActions) ran() []actionRun {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]actionRun(nil), f.runs...)
}

var (
	openAction = app.Action{Source: "claude", ID: "open", Label: "Open session"}
	sendNote   = app.Action{Source: "claude", ID: "send", Label: "Send a note", Input: &app.ActionInput{Prompt: "What to tell the session", Default: "Please "}}
)

func withActions(actions ...app.Action) *fakeBackend {
	be := threeLists()
	be.actions.offered = actions
	return be
}

func requireToast(t *testing.T, h *harness, want string, wantErr bool) {
	t.Helper()
	text, isErr := h.m.toast.current()
	if text != want || isErr != wantErr {
		t.Fatalf("toast = %q (error %t), want %q (error %t)", text, isErr, want, wantErr)
	}
}

func TestActions_TheListingIsBoundedOnlyByThePlugin(t *testing.T) {
	be := withActions(openAction)
	h := newHarness(t, be, nil)
	h.keys("p")
	if be.actions.bounded {
		t.Fatal("the view put its own deadline on the listing; only the plugin's menu_timeout may bound it")
	}
}

func TestActions_NoActionsSaysSo(t *testing.T) {
	for _, tc := range []struct{ key, want string }{{"p", "No actions for this item."}, {"P", "No actions for this list."}} {
		t.Run(tc.key, func(t *testing.T) {
			h := newHarness(t, withActions(), nil)
			h.keys(tc.key)
			if h.m.ov.modals.open() {
				t.Fatal("a menu opened with no actions")
			}
			requireToast(t, h, tc.want, false)
		})
	}
}

func TestActions_MenuRowsCarryNoGlyph(t *testing.T) {
	h := newHarness(t, withActions(openAction, sendNote), nil)
	h.keys("p")
	h.requireText("claude: Open session")
	if h.contains("▸") {
		t.Fatalf("the actions menu draws a glyph before its rows:\n%s", h.screen())
	}
}

func TestActions_ItemMenuListsActionsPrefixedWithTheirSource(t *testing.T) {
	be := withActions(openAction, sendNote)
	h := newHarness(t, be, nil)
	h.keys("p")
	h.requireText("claude: Open session")
	h.requireText("claude: Send a note")
	h.requireText("Actions for “w1”")
	if s := be.actions.subjects[0]; s.Item == nil || s.Item.ID != be.items[0].ID {
		t.Fatalf("asked for %+v, want the selected item", s)
	}
}

func TestActions_PickingAnActionRunsItAndShowsItsMessage(t *testing.T) {
	be := withActions(openAction)
	be.actions.message = "Session opened in tmux window 3"
	h := newHarness(t, be, nil)
	h.keys("p", "enter")
	runs := be.actions.ran()
	if len(runs) != 1 || runs[0].req != openAction.Request("") || runs[0].subject.Item.ID != be.items[0].ID {
		t.Fatalf("runs = %+v", runs)
	}
	if h.m.ov.modals.open() {
		t.Fatal("the menu stays open after picking")
	}
	requireToast(t, h, "Session opened in tmux window 3", false)
}

func TestActions_AnEmptyMessageGetsAShortDefault(t *testing.T) {
	h := newHarness(t, withActions(openAction), nil)
	h.keys("p", "enter")
	requireToast(t, h, "Ran “Open session”.", false)
}

func TestActions_OnlyTheFirstLineOfAMessageIsShown(t *testing.T) {
	be := withActions(openAction)
	be.actions.message = "Opened\nsecond line"
	h := newHarness(t, be, nil)
	h.keys("p", "enter")
	requireToast(t, h, "Opened", false)
}

func TestActions_AFailureShowsItsErrorText(t *testing.T) {
	be := withActions(openAction)
	be.actions.runErr = errors.New("claude: no session for abc")
	h := newHarness(t, be, nil)
	h.keys("p", "enter")
	requireToast(t, h, "claude: no session for abc", true)
}

func TestActions_AFailedListingShowsItsErrorText(t *testing.T) {
	be := withActions()
	be.actions.listErr = errors.New("store unavailable")
	h := newHarness(t, be, nil)
	h.keys("P")
	requireToast(t, h, "store unavailable", true)
}

func TestActions_AnActionWithInputAsksForItFirst(t *testing.T) {
	be := withActions(openAction, sendNote)
	h := newHarness(t, be, nil)
	h.keys("p", "down", "enter")
	if len(be.actions.ran()) != 0 {
		t.Fatal("the action ran before its input was given")
	}
	h.requireText("claude: Send a note")
	h.requireText("What to tell the session")
	h.typeText("rebase")
	h.keys("enter")
	runs := be.actions.ran()
	if len(runs) != 1 || runs[0].req.ID != "send" || runs[0].req.Input == nil || *runs[0].req.Input != "Please rebase" {
		t.Fatalf("runs = %+v, want the default followed by the typed text", runs)
	}
}

func TestActions_CancellingTheInputRunsNothing(t *testing.T) {
	be := withActions(sendNote)
	h := newHarness(t, be, nil)
	h.keys("p", "enter", "esc")
	if h.m.ov.modals.open() || len(be.actions.ran()) != 0 {
		t.Fatalf("esc: dialog open %t, runs %+v", h.m.ov.modals.open(), be.actions.ran())
	}
}

func TestActions_ListMenuRunsOnTheFocusedList(t *testing.T) {
	be := withActions(openAction)
	h := newHarness(t, be, nil)
	h.keys("l", "P")
	h.requireText("Actions for “Home”")
	h.keys("enter")
	runs := be.actions.ran()
	if len(runs) != 1 || runs[0].subject.List == nil || runs[0].subject.List.Name != "Home" || runs[0].subject.Item != nil {
		t.Fatalf("runs = %+v, want one on the Home list", runs)
	}
}

func TestActions_TheViewKeepsWorkingWhileAnActionRuns(t *testing.T) {
	be := withActions(openAction)
	be.actions.gate = make(chan struct{})
	h := newHarness(t, be, nil)
	h.keys("p")
	_, running := h.m.Update(keyMsg("enter"))
	requireToast(t, h, "Running “Open session”…", false)
	h.keys("j")
	if got := h.selectedTitle(); got != "w2" {
		t.Fatalf("selection = %q while the action runs, want w2", got)
	}
	close(be.actions.gate)
	h.run(running)
	requireToast(t, h, "Ran “Open session”.", false)
}

func TestActions_AMenuArrivingOverAnotherDialogIsDropped(t *testing.T) {
	be := withActions(openAction)
	h := newHarness(t, be, nil)
	_, listing := h.m.Update(keyMsg("p"))
	h.keys("A")
	h.run(listing)
	if _, ok := h.m.ov.modals.top().(*assignModal); !ok {
		t.Fatalf("the actions menu covered the open dialog: %T", h.m.ov.modals.top())
	}
}

func TestActions_AMenuArrivingWhileSearchingIsDropped(t *testing.T) {
	be := withActions(openAction)
	h := newHarness(t, be, nil)
	_, listing := h.m.Update(keyMsg("p"))
	h.keys("/")
	h.run(listing)
	if h.m.ov.modals.open() {
		t.Fatal("the actions menu opened over the search field")
	}
}

func TestActions_AMenuArrivingWhileEditingInTheInspectorIsDropped(t *testing.T) {
	be := withActions(openAction)
	h := newHarness(t, be, nil)
	h.keys("z")
	_, listing := h.m.Update(keyMsg("p"))
	h.keys("e")
	if !h.m.ov.editor.active() {
		t.Fatal("e did not open the inline editor in the maximized view")
	}
	h.run(listing)
	if h.m.ov.modals.open() {
		t.Fatal("the actions menu opened over the inline editor")
	}
}

func TestActions_MenuFitsTheSmallestTerminal(t *testing.T) {
	actions := make([]app.Action, 12)
	for i := range actions {
		actions[i] = app.Action{Source: "claude", ID: itoa(i), Label: "An action with a long label " + itoa(i)}
	}
	h := newHarnessWith(t, withActions(actions...), harnessOpts{width: minScreenWidth, height: minScreenHeight})
	h.keys("p")
	view := h.m.ov.modals.top().view()
	if w, ht := textWidthMax(view), lineCount(view); w > minScreenWidth || ht > minScreenHeight {
		t.Fatalf("menu is %dx%d in a %dx%d terminal", w, ht, minScreenWidth, minScreenHeight)
	}
	h.keys("G", "enter")
	if runs := h.be.actions.ran(); len(runs) != 1 || runs[0].req.ID != "11" {
		t.Fatalf("runs = %+v, want the last action", runs)
	}
}

func TestActionRunner_NeverLogsTheInput(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	for _, fail := range []bool{false, true} {
		actions := &fakeActions{}
		if fail {
			actions.runErr = errors.New("exit status 1")
		}
		r := &actionRunner{runs: context.Background(), actions: actions, log: log, inflight: &inflight{}}
		msg := r.run(app.Subject{}, newRunningAction(sendNote, &runningNotice{}), "the secret plan")()
		if done, ok := msg.(actionDoneMsg); !ok || (done.err != nil) != fail {
			t.Fatalf("run returned %#v", msg)
		}
	}
	out := buf.String()
	if strings.Contains(out, "secret plan") {
		t.Fatalf("the input is in the log:\n%s", out)
	}
	for _, want := range []string{"action ran", "action failed", "source=claude", "action=send"} {
		if !strings.Contains(out, want) {
			t.Errorf("log lacks %q:\n%s", want, out)
		}
	}
}

func TestActionsChip_AppearsOnTheSelectedAndHoveredRowsOfAPluginAssignee(t *testing.T) {
	be := withActions(openAction)
	be.items[0].Assignee = "claude:abc"
	be.items[1].Assignee = "claude:def"
	be.items[2].Assignee = "sam"
	h := newHarness(t, be, nil)
	selected, other := h.footerOf("w1"), h.footerOf("w2")
	if !strings.Contains(h.line(selected), actionsGlyph) {
		t.Fatalf("the selected row has actions and must say so:\n%s", h.screen())
	}
	if strings.Contains(h.line(other), actionsGlyph) {
		t.Fatalf("a row that is neither selected nor hovered stays quiet:\n%s", h.screen())
	}
	h.hoverAt(4, other)
	if !strings.Contains(h.line(other), actionsGlyph) {
		t.Fatalf("the hovered row must show the chip:\n%s", h.screen())
	}
}

func TestActionsChip_IsNotShownForAnAssigneeNoPluginOwns(t *testing.T) {
	be := withActions(openAction)
	be.items[0].Assignee = "sam"
	h := newHarness(t, be, nil)
	h.hoverAt(4, h.rowOf("w1"))
	if h.contains(actionsGlyph) {
		t.Fatalf("an ordinary assignee has no actions:\n%s", h.screen())
	}
}

func TestActionsChip_ClickingItOpensTheItemActions(t *testing.T) {
	be := withActions(openAction)
	be.items[1].Assignee = "claude:def"
	h := newHarness(t, be, nil)
	h.hoverAt(4, h.rowOf("w2"))
	h.clickRegion(hitRowActions, forItem(be.items[1].ID))
	h.requireText("Actions for “w2”")
}

func TestActionsChip_ClickingTheAssigneeStillOpensTheAssignDialog(t *testing.T) {
	be := withActions(openAction)
	be.items[0].Assignee = "claude:abc"
	h := newHarness(t, be, nil)
	h.clickRegion(hitRowAssignee, forItem(be.items[0].ID))
	if !h.m.ov.modals.open() || h.contains("Actions for") {
		t.Fatalf("the assignee text must open the assign dialog:\n%s", h.screen())
	}
}

func TestActionsChip_ListHeaderShowsItAndOpensTheListActions(t *testing.T) {
	be := withActions(openAction)
	be.lists[0].Assignee = "claude:abc"
	h := newHarnessWith(t, be, harnessOpts{width: 150, height: 30})
	header := h.regionOf(hitCardHeader, forList(cardOf(be.lists[0].ID)))
	if !strings.Contains(h.line(header.y), actionsGlyph) {
		t.Fatalf("the focused list's header must show the chip:\n%s", h.screen())
	}
	h.clickRegion(hitCardActions, forList(cardOf(be.lists[0].ID)))
	h.requireText("Actions for “Work”")
}

func TestActionsChip_ListHeaderNeverTradesTheAssigneeForAnEllipsis(t *testing.T) {
	be := withActions(openAction)
	be.lists[0].Name = "Work in progress"
	be.lists[0].Assignee = "claude:a"
	h := newHarnessWith(t, be, harnessOpts{width: 150, height: 30})
	header := func(width int, focused bool) string {
		c := h.m.ws.cards[be.lists[0].ID]
		c.setBody(8, 40)
		view := &cardView{
			t: h.m.th, c: c, rect: rect{0, 0, width, 12}, number: 1, focused: focused, statuses: h.m.ws.statuses, marks: h.m.ws.marks,
			keys: h.m.keys, now: testTime, offers: h.m.scr.offers, emit: h.m.hits.emitter(rect{}, rect{}),
		}
		return strings.TrimRight(ansi.Strip(view.lines()[cardPadY]), " ")
	}
	for width := headerAssigneeMinWidth; width <= 60; width++ {
		focused, quiet := header(width, true), header(width, false)
		if !strings.HasSuffix(focused, " "+actionsGlyph) && focused != quiet {
			t.Errorf("width %d: the focused header %q has no chip yet differs from the unfocused %q", width, focused, quiet)
		}
	}
}

func TestActionsChip_HoveringItOnTheSelectedRowKeepsTheRowColors(t *testing.T) {
	be := withActions(openAction)
	be.items[0].Assignee = "claude:abc"
	h := newHarness(t, be, nil)
	row := h.rowOf("w1")
	drawn := func() string { return strings.Split(h.m.frame, "\n")[row] }
	h.hoverAt(4, row)
	before := drawn()
	chip := h.regionOf(hitRowActions, forItem(be.items[0].ID))
	h.hoverAt(chip.x, chip.y)
	if after := drawn(); after != before {
		t.Fatalf("hovering the chip of the selected row repainted the row:\n%q\n%q", before, after)
	}
}

func TestActions_MenuLabelsStartRightAfterTheRowPadding(t *testing.T) {
	h := newHarness(t, withActions(openAction), nil)
	h.keys("p")
	box := h.m.modalRect()
	row := h.line(h.rowOf("claude: Open session"))
	if got, want := strings.Index(row, "claude: Open session"), box.x+boxInsetX+1; got != want {
		t.Fatalf("the label starts at column %d, want %d (the dialog padding and one space):\n%s", got, want, h.screen())
	}
}

func slowActions(actions ...app.Action) *fakeBackend {
	be := withActions(actions...)
	be.actions.listGate = make(chan struct{})
	return be
}

func (h *harness) pressForLoadingPicker(key string) tea.Cmd {
	h.t.Helper()
	_, list := h.m.Update(keyMsg(key))
	started := time.Now()
	msg := list()
	if waited := time.Since(started); waited < app.LoadingGrace || waited > app.LoadingGrace+250*time.Millisecond {
		h.t.Errorf("the loading picker was asked for after %v, want after the %v grace", waited, app.LoadingGrace)
	}
	loading, ok := msg.(actionsLoadingMsg)
	if !ok {
		h.t.Fatal("a slow listing did not ask for a loading picker")
	}
	_, wait := h.m.Update(loading)
	if picker, ok := h.m.ov.modals.top().(*pickerModal); !ok || !picker.loading {
		h.t.Fatalf("top dialog is %T, want a loading picker", h.m.ov.modals.top())
	}
	return wait
}

func TestActions_ASlowListingOpensALoadingPickerAndFillsIt(t *testing.T) {
	be := slowActions(openAction, sendNote)
	h := newHarness(t, be, nil)
	wait := h.pressForLoadingPicker("p")
	picker := h.m.ov.modals.top().(*pickerModal)
	h.requireText("Actions for “w1”")
	h.requireText("Loading…")
	h.keys("j", "k", "enter", "space")
	box := h.m.modalRect()
	h.click(box.x+boxInsetX+3, box.y+boxInsetY+pickerFirstRow)
	if h.m.ov.modals.top() != picker || !picker.loading || len(be.actions.ran()) != 0 {
		t.Fatalf("the loading picker reacted: top %T, loading %t, runs %+v", h.m.ov.modals.top(), picker.loading, be.actions.ran())
	}
	close(be.actions.listGate)
	h.step(wait)
	be.actions.mu.Lock()
	released := be.actions.listCtx.Err() != nil
	be.actions.mu.Unlock()
	if !released {
		t.Error("the answered listing still holds its context")
	}
	if h.m.ov.modals.top() != picker || picker.loading {
		t.Fatalf("the answer did not fill the open picker: top %T, loading %t", h.m.ov.modals.top(), picker.loading)
	}
	h.requireText("claude: Send a note")
	if h.contains("Loading…") {
		t.Fatalf("the filled picker still loads:\n%s", h.screen())
	}
	h.keys("enter")
	if runs := be.actions.ran(); len(runs) != 1 || runs[0].req != openAction.Request("") {
		t.Fatalf("runs = %+v, want the first action", runs)
	}
}

func TestActions_ALoadingPickerClosesWithTheNoticeOrTheError(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		err        error
	}{{"none", "No actions for this item.", nil}, {"failed", "claude: session store locked", errors.New("claude: session store locked")}} {
		t.Run(tc.name, func(t *testing.T) {
			be := slowActions()
			be.actions.listErr = tc.err
			h := newHarness(t, be, nil)
			wait := h.pressForLoadingPicker("p")
			close(be.actions.listGate)
			h.step(wait)
			if h.m.ov.modals.open() {
				t.Fatalf("the picker stays open: %T", h.m.ov.modals.top())
			}
			requireToast(t, h, tc.want, tc.err != nil)
		})
	}
}

func TestActions_DismissingTheLoadingPickerCancelsTheCallAndDropsItsAnswer(t *testing.T) {
	for name, dismiss := range map[string]func(h *harness){
		"esc":           func(h *harness) { h.keys("esc") },
		"ctrl+c":        func(h *harness) { h.keys("ctrl+c") },
		"q":             func(h *harness) { h.keys("q") },
		"outside click": func(h *harness) { h.click(0, 0) },
	} {
		t.Run(name, func(t *testing.T) {
			be := slowActions(openAction)
			h := newHarness(t, be, nil)
			var out bytes.Buffer
			h.m.ctl.log = slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug}))
			wait := h.pressForLoadingPicker("p")
			dismiss(h)
			if h.m.ov.modals.open() {
				t.Fatalf("%s left the picker open", name)
			}
			if !be.actions.cancelledWithin(time.Second) {
				t.Fatalf("%s did not cancel the listing", name)
			}
			h.step(wait)
			if h.m.ov.modals.open() {
				t.Fatalf("the late answer reopened a dialog: %T", h.m.ov.modals.top())
			}
			if text, _ := h.m.toast.current(); text != "" {
				t.Fatalf("the late answer showed %q", text)
			}
			if !strings.Contains(out.String(), `msg="actions dropped; the picker is closed"`) {
				t.Fatalf("the dropped answer is not logged: %q", out.String())
			}
		})
	}
}

func TestActionRunner_ACancelledListingIsNotLoggedAsListed(t *testing.T) {
	var buf bytes.Buffer
	r := &actionRunner{actions: &fakeActions{}, log: slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r.fetch(ctx, actionsRequest{noun: "item"})
	if !strings.Contains(buf.String(), `msg="actions not listed; the request was cancelled"`) || strings.Contains(buf.String(), `msg="actions listed"`) || strings.Contains(buf.String(), "level=WARN") {
		t.Fatalf("log = %q", buf.String())
	}
}

func TestActions_AFastAnswerNeverOpensALoadingPicker(t *testing.T) {
	be := withActions(openAction)
	h := newHarness(t, be, nil)
	_, list := h.m.Update(keyMsg("p"))
	msg := list()
	if _, ok := msg.(actionsMsg); !ok {
		t.Fatalf("a fast listing returned %T, want the actions themselves", msg)
	}
	h.send(msg)
	if picker, ok := h.m.ov.modals.top().(*pickerModal); !ok || picker.loading {
		t.Fatalf("top dialog = %T, want a filled picker", h.m.ov.modals.top())
	}
}

func TestActions_ALoadingPickerIsNotOpenedOverAnotherDialog(t *testing.T) {
	be := slowActions(openAction)
	h := newHarness(t, be, nil)
	_, list := h.m.Update(keyMsg("p"))
	h.keys("A")
	loading, ok := list().(actionsLoadingMsg)
	if !ok {
		t.Fatal("a slow listing did not ask for a loading picker")
	}
	if _, wait := h.m.Update(loading); wait != nil {
		t.Fatal("a loading picker over another dialog waits for its answer")
	}
	if _, ok := h.m.ov.modals.top().(*assignModal); !ok {
		t.Fatalf("top dialog = %T, want the assign dialog", h.m.ov.modals.top())
	}
	if !be.actions.cancelledWithin(time.Second) {
		t.Fatal("the listing nobody waits for was not cancelled")
	}
}

func TestActions_AReportForAClosedPickerIsDropped(t *testing.T) {
	h := newHarness(t, slowActions(openAction), nil)
	var out bytes.Buffer
	h.m.ctl.log = slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug}))
	h.pressForLoadingPicker("p")
	picker := h.m.ov.modals.top().(*pickerModal)
	h.keys("esc")
	if _, next := h.m.Update(pickerProgressMsg{pending: &pendingActions{}, picker: picker, text: "Checking session abc"}); next != nil {
		t.Fatal("the closed picker still waits for reports")
	}
	if h.m.ov.modals.open() || !strings.Contains(out.String(), `msg="actions progress dropped; the picker is closed"`) {
		t.Fatalf("open %t, log %q", h.m.ov.modals.open(), out.String())
	}
}

func whileAnActionRuns(t *testing.T) *harness {
	t.Helper()
	be := withActions(openAction)
	be.actions.gate = make(chan struct{})
	be.actions.runProgress = []app.Report{{Source: "claude", Text: "Sending the brief"}}
	h := newHarness(t, be, nil)
	h.keys("p")
	h.requireText("claude: Open session")
	h.pressAsync("enter")
	requireToast(t, h, "Running “Open session”…", false)
	return h
}

func TestActions_ARunShowsItsReportsUntilItEnds(t *testing.T) {
	h := whileAnActionRuns(t)
	h.await(is[runningActionProgressMsg])
	requireToast(t, h, "Open session: Sending the brief", false)
	h.send(toastExpiredMsg{seq: h.m.toast.seq})
	requireToast(t, h, "Open session: Sending the brief", false)
	close(h.be.actions.gate)
	h.await(is[actionDoneMsg])
	requireToast(t, h, "Ran “Open session”.", false)
	h.send(toastExpiredMsg{seq: h.m.toast.seq})
	requireToast(t, h, "", false)
}

func TestActions_ANoticeDuringARunGivesWayToTheRunAfterItsTime(t *testing.T) {
	h := whileAnActionRuns(t)
	h.await(is[runningActionProgressMsg])
	h.keys("u")
	requireToast(t, h, "Nothing to undo.", false)
	h.send(toastExpiredMsg{seq: h.m.toast.seq})
	requireToast(t, h, "Open session: Sending the brief", false)
	close(h.be.actions.gate)
}

func TestReportFeed_StopsWaitingWhenItsWorkEnds(t *testing.T) {
	feed := newReportFeed()
	close(feed.done)
	got := make(chan tea.Msg, 1)
	go func() { got <- feed.next(func(app.Report) tea.Msg { return "report" })() }()
	select {
	case msg := <-got:
		if msg != nil {
			t.Fatalf("an ended feed delivered %#v", msg)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the report loop outlived its work")
	}
}
