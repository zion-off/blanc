package tui

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/app"
)

const (
	report  = "claude: Looking up session abc"
	refused = "claude refused: Session abc has ended"
)

func named(t testing.TB, rows []savingDialog, name string) savingDialog {
	t.Helper()
	for _, d := range rows {
		if d.name == name {
			return d
		}
	}
	t.Fatalf("no row named %q", name)
	return savingDialog{}
}

func withDefaults(defaults savingDialog, rows []savingDialog) []savingDialog {
	for i := range rows {
		rows[i].isOpen = orDefault(rows[i].isOpen, defaults.isOpen)
		rows[i].label = orDefault(rows[i].label, defaults.label)
		rows[i].refusal = orDefault(rows[i].refusal, defaults.refusal)
	}
	return rows
}

func orDefault[T any](check, fallback func(h checkedHarness) T) func(h checkedHarness) T {
	if check == nil {
		return fallback
	}
	return check
}

type savingDialog struct {
	name    string
	open    func(h checkedHarness)
	submit  []string
	typed   string
	saved   func(h checkedHarness) bool
	isOpen  func(h checkedHarness) bool
	label   func(h checkedHarness) string
	refusal func(h checkedHarness) string
}

func modalOpen(h checkedHarness) bool { return h.m.ov.modals.open() }

var savingDialogs = withDefaults(savingDialog{isOpen: modalOpen, label: checkedHarness.aboveButtons, refusal: checkedHarness.aboveButtons}, []savingDialog{
	{
		name:   "new item",
		open:   func(h checkedHarness) { h.keys("a"); h.typeText("w3") },
		submit: []string{"enter"},
		typed:  "w3",
		saved:  func(h checkedHarness) bool { return h.item("w3").ID != 0 },
	},
	{
		name:   "edit title",
		open:   func(h checkedHarness) { h.keys("e"); h.typeText(" draft") },
		submit: []string{"enter"},
		typed:  "w1 draft",
		saved:  func(h checkedHarness) bool { return h.item("w1 draft").ID != 0 },
	},
	{
		name:   "rename list",
		open:   func(h checkedHarness) { h.keys("r"); h.typeText(" stuff") },
		submit: []string{"enter"},
		typed:  "Work stuff",
		saved:  func(h checkedHarness) bool { return h.list("Work stuff").ID != 0 },
	},
})

func TestSaving_ADialogStaysOpenUntilItsSaveEnds(t *testing.T) {
	for _, d := range savingDialogs {
		t.Run(d.name, func(t *testing.T) {
			t.Run("fast save", func(t *testing.T) {
				h := newCheckedHarness(t, harnessOpts{})
				d.open(h)
				h.submitAnswered(app.Verdict{}, d.submit...)
				if d.isOpen(h) || h.contains(savingLabel) {
					t.Fatalf("a fast save left the dialog open or showed %q:\n%s", savingLabel, h.screen())
				}
				if !d.saved(h) {
					t.Error("the change was not saved")
				}
			})
			t.Run("slow save that is accepted", func(t *testing.T) {
				h := newCheckedHarness(t, harnessOpts{})
				h.checker.Answer(app.Verdict{}, app.Report{Source: "claude", Text: "Looking up session abc"})
				d.open(h)
				if !showsCursor(h.m.frame) {
					t.Fatal("the open field shows no cursor")
				}
				before := len(h.checker.Asked())
				release := h.submitHeld(d.submit...)
				h.settleFor(app.LoadingGrace / 2)
				if got := d.label(h); strings.Contains(got, savingLabel) {
					t.Errorf("%q showed before %v", got, app.LoadingGrace)
				}
				h.awaitGrace()
				if showsCursor(h.m.frame) {
					t.Error("the field shows its cursor while it takes no input")
				}
				h.awaitShows(func() string { return d.label(h) }, savingLabel+" "+report)
				if got, want := h.foregroundAt(savingLabel), foreground(h.m.th, h.m.th.dim); got != want {
					t.Errorf("%q is drawn in %s, want the dim %s", savingLabel, got, want)
				}
				h.keys(d.submit...)
				if asked := len(h.checker.Asked()) - before; asked != 1 {
					t.Errorf("asked %d times; a second submit while saving must be ignored", asked)
				}
				release()
				h.awaitResult()
				if d.isOpen(h) || !d.saved(h) {
					t.Errorf("open %v, saved %v; want the dialog closed and the change saved", d.isOpen(h), d.saved(h))
				}
			})
			t.Run("refusal", func(t *testing.T) {
				h := newCheckedHarness(t, harnessOpts{})
				d.open(h)
				h.submitAnswered(app.Verdict{Refusals: []app.Refusal{{Source: "claude", Reason: "Session abc has ended"}}}, d.submit...)
				if !d.isOpen(h) || d.saved(h) {
					t.Fatalf("open %v, saved %v; a refusal keeps the dialog open and saves nothing", d.isOpen(h), d.saved(h))
				}
				if got := d.refusal(h); got != refused {
					t.Errorf("refusal shows %q, want %q", got, refused)
				}
				if got, want := h.foregroundAt("claude refused:"), foreground(h.m.th, h.m.th.blocked); got != want {
					t.Errorf("the refusal is drawn in %s, want the red %s", got, want)
				}
				if !h.contains(d.typed) {
					t.Errorf("the dialog lost the typed text %q:\n%s", d.typed, h.screen())
				}
				h.submitAnswered(app.Verdict{}, d.submit...)
				if d.isOpen(h) || !d.saved(h) {
					t.Errorf("open %v, saved %v; the dialog takes input again after a refusal", d.isOpen(h), d.saved(h))
				}
			})
			t.Run("failed check", func(t *testing.T) {
				h := newCheckedHarness(t, harnessOpts{})
				d.open(h)
				h.submitAnswered(app.Verdict{Failures: []app.FailedCheck{{Source: "claude", Reason: "timed out after 5s"}}}, d.submit...)
				if d.isOpen(h) || !d.saved(h) {
					t.Fatalf("open %v, saved %v; a failed check saves and closes", d.isOpen(h), d.saved(h))
				}
				h.requireText("Saved without claude's check: timed out after 5s")
			})
			t.Run("esc", func(t *testing.T) {
				h := newCheckedHarness(t, harnessOpts{})
				d.open(h)
				h.submitHeld(d.submit...)
				h.awaitGrace()
				h.keys("esc")
				if d.isOpen(h) {
					t.Fatal("Esc left the dialog open")
				}
				h.awaitResult()
				if d.saved(h) || h.contains("context canceled") {
					t.Errorf("saved %v after Esc, screen:\n%s", d.saved(h), h.screen())
				}
			})
		})
	}
}

func TestButtonBar_DimsOnlyOnceItsSaveShows(t *testing.T) {
	th := newTheme(themeDark, nil, cornersSquare)
	save := &saveState{}
	bar := newButtonBar(th, save.showing, "OK", "Cancel")
	lit, dim := th.paint(th.onAccent, th.accent, attrBold, "  OK  "), th.paint(th.dim, th.fillOnCard, 0, "  OK  ")
	if idle := bar.render(); !strings.Contains(idle, lit) {
		t.Fatalf("an idle bar does not offer OK in the accent: %q", idle)
	}
	j := newJob("edit title", save)
	save.started(j)
	if fast := bar.render(); !strings.Contains(fast, lit) {
		t.Errorf("the buttons dimmed before the grace, so a fast save flashes them: %q", fast)
	}
	save.graced(j)
	if slow := bar.render(); strings.Contains(slow, lit) || !strings.Contains(slow, dim) {
		t.Errorf("a slow save still offers OK: %q", slow)
	}
}

func TestSaving_AClickOutsideADialogThatSavesCancelsTheSave(t *testing.T) {
	for _, d := range savingDialogs {
		t.Run(d.name, func(t *testing.T) {
			h := newCheckedHarness(t, harnessOpts{})
			d.open(h)
			release := h.submitHeld(d.submit...)
			h.awaitGrace()
			h.press(0, 0)
			if d.isOpen(h) {
				t.Fatal("the click outside left the dialog open")
			}
			release()
			h.awaitResult()
			if d.saved(h) {
				t.Error("the change was saved after a click outside closed its dialog")
			}
		})
	}
}

func TestSaving_ADialogShowsEveryRefusalOnOneLine(t *testing.T) {
	h := newCheckedHarness(t, harnessOpts{})
	d := named(t, savingDialogs, "new item")
	d.open(h)
	h.submitAnswered(app.Verdict{Refusals: []app.Refusal{{Source: "claude", Reason: "Session abc has ended"}, {Source: "ci", Reason: "Checks are running"}}}, d.submit...)
	if got := d.refusal(h); !strings.HasPrefix(got, "claude refused: Session abc has ended ·") || !strings.HasSuffix(got, "…") {
		t.Errorf("line = %q, want the refusals on one line cut to fit", got)
	}
}

func TestSaving_AChangeSavedAfterItsDialogClosedStillShows(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	save := &saveState{onSaved: func() {}}
	j := abandonedSave(save)
	be.items[0].Title = "w1 draft"
	h.send(opResultMsg{job: j, plan: plan(true, be.lists[0].ID), selectItem: be.items[0].ID})
	h.requireText("w1 draft")
}

func TestOperations_LogAFailedSaveAtTheLevelOfItsCause(t *testing.T) {
	cases := []struct {
		name string
		err  error
		line string
	}{
		{"cancelled", context.Canceled, `level=DEBUG msg="operation cancelled" op="edit title"`},
		{"refused", &app.RefusedError{Refusals: []app.Refusal{{Source: "claude", Reason: "No"}}}, `level=INFO msg="operation refused" op="edit title"`},
		{"failed", errors.New("disk full"), `level=WARN msg="operation failed" op="edit title"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var logs syncBuffer
			log := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
			ops := &operations{ctx: context.Background(), checkLimit: checkLimit(0), log: log, inflight: &inflight{}}
			ops.run("edit title", reloadPlan{}, func(context.Context) (outcome, error) { return outcome{}, tc.err })()
			if !strings.Contains(logs.String(), tc.line) {
				t.Errorf("log = %q, want %s", logs.String(), tc.line)
			}
		})
	}
}

func refusedSave(save *saveState) *job {
	j := newJob("edit title", save)
	save.started(j)
	save.finished(j, errors.New(refused))
	return j
}

func abandonedSave(save *saveState) *job {
	j := newJob("edit title", save)
	save.started(j)
	save.cancel()
	return j
}

func TestSaveState_IgnoresTheResultOfASaveItGaveUpOn(t *testing.T) {
	save := &saveState{}
	saved := false
	save.onSaved = func() { saved = true }
	abandoned := abandonedSave(save)
	if save.finished(abandoned, nil); saved {
		t.Error("a save given up with Esc still closed the dialog when it ended")
	}
	if save.finished(abandoned, errors.New("disk full")) {
		t.Error("the dialog claimed the error of a save it gave up on, so nobody would see it")
	}
}

func TestSaveState_AGraceForASaveThatEndedDoesNotShowTheNext(t *testing.T) {
	save := &saveState{}
	first := refusedSave(save)
	second := newJob("edit title", save)
	save.started(second)
	if save.graced(first); save.showing() {
		t.Error("the grace of a save that ended showed the next save before its own grace")
	}
}

func TestSaveState_ASaveStartedAfterARefusalClearsIt(t *testing.T) {
	th := newTheme(themeDark, nil, cornersSquare)
	save := &saveState{}
	refusedSave(save)
	second := newJob("edit title", save)
	save.started(second)
	save.graced(second)
	if line, _ := save.line(th); line != savingLabel {
		t.Errorf("line = %q, want %q; a save started by a click must clear the refusal", line, savingLabel)
	}
}

func TestSaveState_AReportFromASaveThatEndedDoesNotShowOnTheNext(t *testing.T) {
	th := newTheme(themeDark, nil, cornersSquare)
	save := &saveState{}
	first := refusedSave(save)
	first.progress.Report(app.Report{Source: "claude", Text: "stale"})
	second := newJob("edit title", save)
	save.started(second)
	save.graced(second)
	save.reported(first)
	if line, _ := save.line(th); line != savingLabel {
		t.Errorf("line = %q, want %q; a report from the save that ended reached the next", line, savingLabel)
	}
}

func TestInputModal_TypingClearsARefusal(t *testing.T) {
	th := newTheme(themeDark, nil, cornersSquare)
	m := newInputModal(th, inputSpec{title: "Edit title", initial: "w1"}, func(*saveState, string) tea.Cmd { return nil })
	save := m.saving()
	refusedSave(save)
	if !strings.Contains(ansiStrip(m.view()), refused) {
		t.Fatalf("the refusal is not shown:\n%s", ansiStrip(m.view()))
	}
	stack := &modalStack{}
	stack.push(m)
	stack.update(keyMsg("x"))
	if strings.Contains(ansiStrip(m.view()), refused) {
		t.Errorf("the refusal stayed after typing:\n%s", ansiStrip(m.view()))
	}
}

func TestJob_StopsWatchingReportsWhenItEnds(t *testing.T) {
	j := newJob("edit title", &saveState{})
	close(j.done)
	got := make(chan tea.Msg, 1)
	go func() { got <- j.nextReport()() }()
	select {
	case msg := <-got:
		if msg != nil {
			t.Errorf("a finished job reported %T", msg)
		}
	case <-time.After(time.Second):
		t.Error("the report watch outlived its job")
	}
}
