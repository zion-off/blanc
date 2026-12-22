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
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/testsupport"
)

const (
	report    = "claude: Looking up session abc"
	refused   = "claude refused: Session abc has ended"
	unchecked = "Saved without claude's check: timed out after 5s"
)

var (
	refusal     = app.Verdict{Refusals: []app.Refusal{{Source: "claude", Reason: "Session abc has ended"}}}
	failedCheck = app.Verdict{Failures: []app.FailedCheck{{Source: "claude", Reason: "timed out after 5s"}}}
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

func after(label string, lines func(h checkedHarness) []string) func(h checkedHarness) string {
	return func(h checkedHarness) string {
		for _, line := range lines(h) {
			if _, rest, ok := strings.Cut(line, label); ok {
				shown, _, _ := strings.Cut(rest, "]")
				return strings.TrimSpace(shown)
			}
		}
		h.t.Fatalf("nothing shows %q", label)
		return ""
	}
}

func screenLines(h checkedHarness) []string { return splitLines(h.screen()) }

func shows(got, want string) bool {
	cut, truncated := strings.CutSuffix(got, "…")
	return got == want || truncated && strings.HasPrefix(want, cut) && strings.HasPrefix(cut, savingLabel)
}

func openNewItem(h checkedHarness) { h.keys("a"); h.typeText("w3") }

func openNotes(h checkedHarness) { h.keys("N"); h.typeText("a note") }

func openAssignItem(h checkedHarness) { h.keys("A"); h.typeText("sam") }

func openDeleteItem(h checkedHarness) { h.keys("D") }

func openNewList(h checkedHarness) { h.keys("n"); h.typeText("Ideas") }

var savingDialogs = withDefaults(savingDialog{isOpen: modalOpen, label: checkedHarness.aboveButtons, refusal: checkedHarness.aboveButtons}, []savingDialog{
	{
		name:   "new item",
		open:   openNewItem,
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
	{
		name:   "notes",
		open:   openNotes,
		submit: []string{"ctrl+s"},
		typed:  "a note",
		saved:  func(h checkedHarness) bool { return h.item("w1").Notes == "a note" },
	},
	{
		name:   "assign item",
		open:   openAssignItem,
		submit: []string{"enter"},
		typed:  "sam",
		saved:  func(h checkedHarness) bool { return h.item("w1").Assignee == "sam" },
	},
	{
		name:   "assign list",
		open:   func(h checkedHarness) { h.keys("@"); h.typeText("sam") },
		submit: []string{"enter"},
		typed:  "sam",
		saved:  func(h checkedHarness) bool { return h.list("Work").Assignee == "sam" },
	},
	{
		name:   "delete item",
		open:   openDeleteItem,
		submit: []string{"y"},
		typed:  "Delete “w1”?",
		saved:  func(h checkedHarness) bool { return h.item("w1").ID == 0 },
	},
	{
		name:   "delete list",
		open:   func(h checkedHarness) { h.keys("X") },
		submit: []string{"y"},
		typed:  "Delete the list “Work”",
		saved:  func(h checkedHarness) bool { return h.list("Work").ID == 0 },
	},
	{
		name:    "move to list",
		open:    func(h checkedHarness) { h.keys("m") },
		submit:  []string{"enter"},
		typed:   "Home",
		saved:   func(h checkedHarness) bool { return h.item("w1").ListID == h.list("Home").ID },
		label:   after("Home", checkedHarness.dialogLines),
		refusal: checkedHarness.notice,
	},
	{
		name: "category of a new status",
		open: func(h checkedHarness) {
			h.keys("s", "j", "j", "j", "j", "j", "enter")
			h.typeText("Review")
			h.keys("enter")
		},
		submit:  []string{"enter"},
		typed:   "Open — not started",
		saved:   func(h checkedHarness) bool { return h.item("w1").Status == "review" },
		label:   after("Open — not started", checkedHarness.dialogLines),
		refusal: checkedHarness.notice,
	},
	{
		name:    "new list",
		open:    openNewList,
		submit:  []string{"enter"},
		typed:   "Ideas",
		saved:   func(h checkedHarness) bool { return h.list("Ideas").ID != 0 },
		isOpen:  func(h checkedHarness) bool { return h.m.ov.field.active },
		label:   after("Ideas", screenLines),
		refusal: checkedHarness.notice,
	},
})

func TestSaving_TheLineOfADialogKeepsABlankRowOnEachSide(t *testing.T) {
	dialogs := []struct {
		savingDialog
		confirm string
	}{
		{named(t, savingDialogs, "new item"), "Add"},
		{named(t, savingDialogs, "notes"), "Save"},
		{named(t, savingDialogs, "assign item"), "OK"},
		{named(t, savingDialogs, "delete item"), "Delete"},
	}
	for _, d := range dialogs {
		t.Run(d.name, func(t *testing.T) {
			t.Run("saving", func(t *testing.T) {
				h := newCheckedHarness(t, harnessOpts{})
				d.open(h)
				h.submitHeld(d.submit...)
				dlg := h.m.th.dialog()
				h.settleFor(app.LoadingGrace / 2)
				if got, want := h.buttonColor(d.confirm), foreground(dlg, dlg.onAccent); got != want {
					t.Errorf("%s color = %s before the grace, want the lit %s", d.confirm, got, want)
				}
				h.awaitGrace()
				h.requireBreathingRoom(savingLabel)
				if got, want := h.buttonColor(d.confirm), foreground(dlg, dlg.dim); got != want {
					t.Errorf("%s color = %s while saving, want dim %s", d.confirm, got, want)
				}
			})
			t.Run("refused", func(t *testing.T) {
				h := newCheckedHarness(t, harnessOpts{})
				d.open(h)
				h.submitAnswered(refusal, d.submit...)
				h.requireBreathingRoom(refused)
				buttons := h.rowOf("Cancel")
				h.keys("right")
				if h.contains(refused) {
					t.Fatalf("the key left the refusal:\n%s", h.screen())
				}
				if moved := h.rowOf("Cancel"); moved != buttons {
					t.Errorf("the buttons moved from row %d to %d when a key cleared the refusal", buttons, moved)
				}
				h.checker.Answer(app.Verdict{})
				h.clickButton(d.confirm)
				testsupport.Eventually(t, "a save from a click on "+d.confirm+" drawn below the refusal", func() bool { return d.saved(h) })
			})
		})
	}
}

func TestSaving_ADialogStaysOpenUntilItsSaveEnds(t *testing.T) {
	for _, d := range savingDialogs {
		t.Run(d.name, func(t *testing.T) { checkSavingOutcomes(t, d) })
	}
}

func inspectorNote(h checkedHarness) string {
	return strings.TrimSpace(strings.Join(h.m.ov.editor.block(h.m.w, limitRows(h.m.h)).notes, " "))
}

func editorOpen(h checkedHarness) bool { return h.m.ov.editor.active() }

var inspectorFields = withDefaults(savingDialog{isOpen: editorOpen, label: inspectorNote, refusal: inspectorNote}, []savingDialog{
	{
		name:   "title",
		open:   func(h checkedHarness) { h.keys("z", "e"); h.typeText(" draft") },
		submit: []string{"enter"},
		typed:  "w1 draft",
		saved:  func(h checkedHarness) bool { return h.item("w1 draft").ID != 0 },
	},
	{
		name:   "assignee",
		open:   func(h checkedHarness) { h.keys("z", "A"); h.typeText("sam") },
		submit: []string{"enter"},
		typed:  "sam",
		saved:  func(h checkedHarness) bool { return h.item("w1").Assignee == "sam" },
	},
	{
		name:   "notes",
		open:   func(h checkedHarness) { h.keys("z", "N"); h.typeText("a note") },
		submit: []string{"ctrl+s"},
		typed:  "a note",
		saved:  func(h checkedHarness) bool { return h.item("w1").Notes == "a note" },
	},
	{
		name: "metadata",
		open: func(h checkedHarness) {
			h.keys("z", "M")
			h.typeText("ticket")
			h.keys("enter")
			h.typeText("ENG-1")
		},
		submit: []string{"enter"},
		typed:  "ENG-1",
		saved:  func(h checkedHarness) bool { return h.item("w1").Meta["ticket"] == "ENG-1" },
	},
})

func TestSaving_TheLineOfAnInspectorFieldKeepsABlankRowOnEachSide(t *testing.T) {
	long := app.Report{Source: "claude", Text: strings.Repeat("Looking up session abc ", 6)}
	longRefusal := app.Refusal{Source: "claude", Reason: strings.Repeat("Session abc has ended ", 6)}
	for _, d := range inspectorFields {
		t.Run(d.name, func(t *testing.T) {
			t.Run("saving with a long report", func(t *testing.T) {
				h := newCheckedHarness(t, harnessOpts{})
				d.open(h)
				h.checker.Answer(app.Verdict{}, long)
				h.submitHeld(d.submit...)
				h.awaitGrace()
				h.awaitShows(func() string { return inspectorNote(h) }, savingText(long))
				h.requireBreathingRoomIn(h.inspectorLines(), savingLabel)
			})
			t.Run("refused with a long reason", func(t *testing.T) {
				h := newCheckedHarness(t, harnessOpts{})
				d.open(h)
				h.submitAnswered(app.Verdict{Refusals: []app.Refusal{longRefusal}}, d.submit...)
				h.requireBreathingRoomIn(h.inspectorLines(), "claude refused:")
			})
		})
	}
}

func TestSaving_AnInspectorFieldStaysOpenUntilItsSaveEnds(t *testing.T) {
	for _, d := range inspectorFields {
		t.Run(d.name, func(t *testing.T) { checkSavingOutcomes(t, d) })
	}
}

func checkSavingOutcomes(t *testing.T, d savingDialog) {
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
		before := len(h.checker.Asked())
		release := h.submitHeld(d.submit...)
		h.settleFor(app.LoadingGrace / 2)
		if got := d.label(h); strings.Contains(got, savingLabel) {
			t.Errorf("%q showed before %v", got, app.LoadingGrace)
		}
		h.awaitGrace()
		h.awaitShows(func() string { return d.label(h) }, savingLabel+" "+report)
		dim := h.m.th.dim
		if h.m.ov.modals.open() {
			dim = h.m.th.dialog().dim
		}
		if got, want := h.foregroundAt(savingLabel), foreground(h.m.th, dim); got != want {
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
		h.submitAnswered(refusal, d.submit...)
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
		h.submitAnswered(failedCheck, d.submit...)
		if d.isOpen(h) || !d.saved(h) {
			t.Fatalf("open %v, saved %v; a failed check saves and closes", d.isOpen(h), d.saved(h))
		}
		if got := h.notice(); got != unchecked {
			t.Errorf("notice = %q, want %q", got, unchecked)
		}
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
}

func TestButtonBar_DimsOnlyOnceItsSaveShows(t *testing.T) {
	th := newTheme(themeDark, nil, cornersSquare)
	save := &saveState{}
	bar := newButtonBar(th, save.showing, "OK", "Cancel")
	lit, dim := th.paint(th.onAccent, th.accent, attrBold, "  OK  "), th.paint(th.dim, th.fillOnCard, 0, "  OK  ")
	if idle := bar.render(40); !strings.Contains(idle, lit) {
		t.Fatalf("an idle bar does not offer OK in the accent: %q", idle)
	}
	j := newJob(save)
	save.started(j)
	if fast := bar.render(40); !strings.Contains(fast, lit) {
		t.Errorf("the buttons dimmed before the grace, so a fast save flashes them: %q", fast)
	}
	save.graced(j)
	if slow := bar.render(40); strings.Contains(slow, lit) || !strings.Contains(slow, dim) {
		t.Errorf("a slow save still offers OK: %q", slow)
	}
}

func TestSaving_AFieldHidesItsCursorWhileItSaves(t *testing.T) {
	cases := []struct {
		label string
		savingDialog
	}{
		{"text dialog", named(t, savingDialogs, "new item")},
		{"notes dialog", named(t, savingDialogs, "notes")},
		{"assign dialog", named(t, savingDialogs, "assign item")},
		{"inspector title", named(t, inspectorFields, "title")},
		{"inspector notes", named(t, inspectorFields, "notes")},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			h := newCheckedHarness(t, harnessOpts{})
			tc.open(h)
			if !showsCursor(h.m.frame) {
				t.Fatalf("the open field shows no cursor:\n%s", h.screen())
			}
			h.submitHeld(tc.submit...)
			h.awaitGrace()
			if showsCursor(h.m.frame) {
				t.Error("the field shows its cursor while it takes no input")
			}
		})
	}
}

func TestSaving_AClickOutsideADialogThatSavesCancelsTheSave(t *testing.T) {
	for _, name := range []string{"new item", "notes", "assign item", "delete item", "move to list"} {
		d := named(t, savingDialogs, name)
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
	save := &saveState{}
	save.whenSaved(func() {})
	j := abandonedSave(save)
	stored := h.heldItem(be.items[0].ID)
	stored.Title, stored.UpdatedAt = "w1 draft", stored.UpdatedAt.Add(time.Second)
	h.send(opResultMsg{job: j, out: outcome{written: domain.ItemsWritten{Items: []domain.Item{stored}}, selectItem: stored.ID}})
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
			ops := &operations{ctx: context.Background(), checkLimit: checkLimit(0), log: log, inflight: &inflight{}, owner: unmarked{}}
			ops.run(saveOf("edit title"), func(context.Context) (outcome, error) { return outcome{}, tc.err })()
			if !strings.Contains(logs.String(), tc.line) {
				t.Errorf("log = %q, want %s", logs.String(), tc.line)
			}
		})
	}
}

func refusedSave(save *saveState) *job {
	j := newJob(save)
	save.started(j)
	save.finished(j, errors.New(refused))
	return j
}

func abandonedSave(save *saveState) *job {
	j := newJob(save)
	save.started(j)
	save.cancel()
	return j
}

func TestSaveState_IgnoresTheResultOfASaveItGaveUpOn(t *testing.T) {
	save := &saveState{}
	saved := false
	save.whenSaved(func() { saved = true })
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
	second := newJob(save)
	save.started(second)
	if save.graced(first); save.showing() {
		t.Error("the grace of a save that ended showed the next save before its own grace")
	}
}

func TestSaveState_ASaveStartedAfterARefusalClearsIt(t *testing.T) {
	th := newTheme(themeDark, nil, cornersSquare)
	save := &saveState{}
	refusedSave(save)
	second := newJob(save)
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
	second := newJob(save)
	save.started(second)
	save.graced(second)
	save.reported(first)
	if line, _ := save.line(th); line != savingLabel {
		t.Errorf("line = %q, want %q; a report from the save that ended reached the next", line, savingLabel)
	}
}

func TestSaving_TypingClearsARefusal(t *testing.T) {
	th := newTheme(themeDark, nil, cornersSquare)
	cases := []struct {
		name   string
		dialog func() (modal, *saveState)
	}{
		{"text dialog", func() (modal, *saveState) {
			m := newInputModal(th, inputSpec{title: "Edit title", initial: "w1"}, func(*saveState, string) tea.Cmd { return nil })
			return m, m.save
		}},
		{"notes dialog", func() (modal, *saveState) {
			m := newNotesModal(th, "Notes", "", func(*saveState, string) tea.Cmd { return nil }, func(modal) {})
			return m, m.save
		}},
	}
	inputs := []struct {
		name string
		msg  tea.Msg
	}{{"a key", keyMsg("x")}, {"a paste", tea.PasteMsg{Content: "x"}}}
	for _, tc := range cases {
		for _, in := range inputs {
			t.Run(tc.name+", "+in.name, func(t *testing.T) {
				m, save := tc.dialog()
				refusedSave(save)
				if !strings.Contains(ansiStrip(m.view()), refused) {
					t.Fatalf("the refusal is not shown:\n%s", ansiStrip(m.view()))
				}
				stack := &modalStack{}
				stack.push(m)
				stack.update(in.msg)
				if strings.Contains(ansiStrip(m.view()), refused) {
					t.Errorf("the refusal stayed after %s:\n%s", in.name, ansiStrip(m.view()))
				}
			})
		}
	}
}

func TestSaving_TheAssigneeMenuWaitsWhileItsDialogSaves(t *testing.T) {
	h := newCheckedHarness(t, harnessOpts{})
	h.openAssigneeMenuWithAlex("A")
	before := len(h.checker.Asked())
	h.keys("down")
	release := h.submitHeld("enter")
	h.awaitGrace()
	if !h.m.ov.modals.open() {
		t.Fatal("picking a suggestion closed the dialog before its save ended")
	}
	h.keys("up", "down", "enter")
	h.clickDialogText("alex")
	if asked := len(h.checker.Asked()) - before; asked != 1 {
		t.Errorf("asked %d times; the menu must not start another save while one runs", asked)
	}
	release()
	h.awaitResult()
	if h.m.ov.modals.open() || h.item("w1").Assignee != "alex" {
		t.Errorf("open %v, assignee %q; want the pick saved and the dialog closed", h.m.ov.modals.open(), h.item("w1").Assignee)
	}
}

func TestSaving_AConfirmButtonThatMovedUnderAStillPointerIsNotPressed(t *testing.T) {
	confirmed := 0
	m := newConfirmModal(newTheme(themeDark, nil, cornersSquare), confirmSpec{title: "Delete item", message: "Delete “w1”?", confirm: "Delete"}, discardLog(), func(*saveState) tea.Cmd {
		confirmed++
		return nil
	})
	m.view()
	x := m.bar.centerOf(0)
	moved := m.buttonRow() + 2
	m.update(modalMouse{x: x, y: moved, kind: mouseMotion})
	refusedSave(m.save)
	if m.buttonRow() != moved {
		t.Fatalf("the buttons are on row %d after the refusal, want %d", m.buttonRow(), moved)
	}
	m.view()
	if m.update(modalMouse{x: x, y: moved, kind: mousePress}); confirmed != 0 {
		t.Fatal("a press on buttons that moved under a still pointer confirmed")
	}
	if m.update(modalMouse{x: x, y: moved, kind: mousePress}); confirmed != 1 {
		t.Errorf("the next press confirmed %d times, want once", confirmed)
	}
}

func typeX(h checkedHarness) { h.typeText("x") }

func pasteX(h checkedHarness) { h.send(tea.PasteMsg{Content: "x"}) }

type inputWhileSaving struct {
	name      string
	open      func(h checkedHarness)
	submit    []string
	interfere func(h checkedHarness)
	untouched func(h checkedHarness) bool
}

func typingWhileSaving(t *testing.T) []inputWhileSaving {
	places := []struct {
		label string
		savingDialog
	}{
		{"text dialog", named(t, savingDialogs, "new item")},
		{"notes dialog", named(t, savingDialogs, "notes")},
		{"new list field", named(t, savingDialogs, "new list")},
		{"inspector field", named(t, inspectorFields, "title")},
	}
	inputs := []struct {
		name  string
		input func(h checkedHarness)
	}{{"typing", typeX}, {"pasting", pasteX}}
	var attempts []inputWhileSaving
	for _, p := range places {
		for _, in := range inputs {
			attempts = append(attempts, inputWhileSaving{
				name: p.label + ", " + in.name, open: p.open, submit: p.submit, interfere: in.input,
				untouched: func(h checkedHarness) bool { return !h.contains(p.typed + "x") },
			})
		}
	}
	return attempts
}

func TestSaving_ADialogTakesNoInputWhileItSaves(t *testing.T) {
	attempts := append(typingWhileSaving(t),
		inputWhileSaving{"picker, clicking another row", named(t, savingDialogs, "move to list").open, []string{"enter"},
			func(h checkedHarness) { h.clickDialogText("Reading") },
			func(h checkedHarness) bool {
				return !strings.Contains(after("Reading", checkedHarness.dialogLines)(h), savingLabel)
			}},
		inputWhileSaving{"inspector field, clicking away", named(t, inspectorFields, "title").open, []string{"enter"},
			func(h checkedHarness) { h.click(1, h.m.h-2) },
			func(h checkedHarness) bool { return h.m.ov.editor.active() }},
		inputWhileSaving{"inspector assignee, picking a suggestion", openInspectorAssigneeWithAlex, []string{"enter"},
			func(h checkedHarness) {
				r := h.regionOf(hitInspectorSuggestion, func(hitTarget) bool { return true })
				h.hoverAt(r.x, r.y)
				h.click(r.x, r.y)
			},
			func(h checkedHarness) bool { return h.m.ov.editor.active() }},
	)
	for _, a := range attempts {
		t.Run(a.name, func(t *testing.T) {
			h := newCheckedHarness(t, harnessOpts{})
			a.open(h)
			before := len(h.checker.Asked())
			h.submitHeld(a.submit...)
			h.awaitGrace()
			a.interfere(h)
			if !a.untouched(h) {
				t.Errorf("the input changed the dialog while it saved:\n%s", h.screen())
			}
			if asked := len(h.checker.Asked()) - before; asked != 1 {
				t.Errorf("asked %d times, want once", asked)
			}
		})
	}
}

func TestPicker_ShowsSavingDimAfterThePickedLabel(t *testing.T) {
	h := newCheckedHarness(t, harnessOpts{})
	h.keys("m")
	h.submitHeld("enter")
	h.awaitGrace()
	dlg := h.m.th.dialog()
	row := h.rowOf(savingLabel)
	if got, want := h.foregroundOnRow(row, "Home"), foreground(dlg, dlg.onAccent); got != want {
		t.Errorf("label color = %s, want %s", got, want)
	}
	if got, want := h.foregroundOnRow(row, savingLabel), foreground(dlg, dlg.dim); got != want {
		t.Errorf("%s color = %s, want dim %s", savingLabel, got, want)
	}
}

func (h checkedHarness) openAssigneeMenuWithAlex(key string) {
	h.t.Helper()
	alex := "alex"
	if _, err := h.svc.Items.Update(context.Background(), []domain.Item{h.item("h1")}, domain.ItemPatch{Assignee: &alex}); err != nil {
		h.t.Fatal(err)
	}
	h.pressAsync(key)
	h.await(func(msg tea.Msg) bool { return is[suggestionsMsg](msg) && h.contains("alex") })
}

func openInspectorAssigneeWithAlex(h checkedHarness) {
	h.keys("z")
	h.openAssigneeMenuWithAlex("A")
	h.typeText("a")
}

func TestSaving_TheInspectorShowsTheLineBelowTheAssigneeMenu(t *testing.T) {
	h := newCheckedHarness(t, harnessOpts{})
	openInspectorAssigneeWithAlex(h)
	h.submitHeld("enter")
	h.awaitGrace()
	menu, label := h.rowOf("alex"), h.rowOf(savingLabel)
	if label <= menu {
		t.Errorf("%s on row %d sits above the menu on row %d:\n%s", savingLabel, label, menu, h.screen())
	}
	h.requireBreathingRoomIn(h.inspectorLines(), savingLabel)
}
