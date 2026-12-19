package tui

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/zion-off/blanc/internal/app"
)

type actionRun struct {
	subject app.Subject
	action  app.Action
	input   string
}

type fakeActions struct {
	mu       sync.Mutex
	offered  []app.Action
	listErr  error
	message  string
	runErr   error
	gate     chan struct{}
	subjects []app.Subject
	runs     []actionRun
}

func (f *fakeActions) Actions(_ context.Context, subject app.Subject) ([]app.Action, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.subjects = append(f.subjects, subject)
	return f.offered, f.listErr
}

func (f *fakeActions) Run(_ context.Context, subject app.Subject, action app.Action, input string) (string, error) {
	f.mu.Lock()
	gate := f.gate
	f.runs = append(f.runs, actionRun{subject: subject, action: action, input: input})
	message, err := f.message, f.runErr
	f.mu.Unlock()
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
	if len(runs) != 1 || runs[0].action != openAction || runs[0].input != "" || runs[0].subject.Item.ID != be.items[0].ID {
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
	if len(runs) != 1 || runs[0].action.ID != "send" || runs[0].input != "Please rebase" {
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
	if runs := h.be.actions.ran(); len(runs) != 1 || runs[0].action.ID != "11" {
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
		r := &actionRunner{ctx: context.Background(), actions: actions, log: log, inflight: &inflight{}}
		msg := r.run(app.Subject{}, sendNote, "the secret plan")()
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
