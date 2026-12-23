package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/zion-off/blanc/internal/domain"
)

type recordedSaves struct {
	calls []string
	owner saveOwner
	job   *job
}

func (r *recordedSaves) by(owner saveOwner) itemSaves {
	r.owner = owner
	return r
}

func (r *recordedSaves) setTitle(_, id int64, v string) tea.Cmd {
	return r.record("title", id, v)
}

func (r *recordedSaves) setAssignee(_, id int64, v string) tea.Cmd {
	return r.record("assignee", id, v)
}

func (r *recordedSaves) setNotes(_, id int64, v string) tea.Cmd {
	return r.record("notes", id, v)
}

func (r *recordedSaves) setMeta(_, id int64, key, v string) tea.Cmd {
	return r.record("meta "+key, id, v)
}

func (r *recordedSaves) unsetMeta(_, id int64, key string) tea.Cmd {
	return r.record("unmeta "+key, id, "")
}

func (r *recordedSaves) record(what string, id int64, v string) tea.Cmd {
	r.calls = append(r.calls, fmt.Sprintf("%s %d %q", what, id, v))
	r.job = newJob(r.owner)
	return r.owner.started(r.job)
}

type fixedSource struct{ it domain.Item }

func (f fixedSource) item(_, id int64) (domain.Item, bool) { return f.it, id == f.it.ID }

type editorRig struct {
	t     *testing.T
	ed    *inlineEditor
	saves *recordedSaves
}

func newEditorRig(t *testing.T, it domain.Item) *editorRig {
	saves := &recordedSaves{}
	th := newTheme(themeDark, nil, cornersSquare)
	return &editorRig{t: t, saves: saves, ed: newInlineEditor(th, saves.by, fixedSource{it}, &suggester{menus: context.Background(), assignees: &fakeAssignees{}, log: discardLog()}, discardLog())}
}

func (r *editorRig) finish(err error) bool { return r.saves.job.finish(err) }

func (r *editorRig) begin(kind fieldKind, key string) {
	r.ed.begin(editRequest{target: editTarget{1, 7}, kind: kind, key: key})
}

func (r *editorRig) keys(keys ...string) {
	for _, k := range keys {
		r.ed.key(keyMsg(k))
	}
}

func (r *editorRig) typeText(text string) {
	for _, c := range text {
		r.ed.key(tea.KeyPressMsg{Code: c, Text: string(c)})
	}
}

func (r *editorRig) wantCalls(want ...string) {
	r.t.Helper()
	if fmt.Sprint(r.saves.calls) != fmt.Sprint(want) {
		r.t.Fatalf("saves = %v, want %v", r.saves.calls, want)
	}
}

func sampleItem() domain.Item {
	it := domain.Item{ID: 7, ListID: 1, Title: "Write docs", Assignee: "alex", Notes: "first"}
	it.Meta = domain.Meta{"branch": "main"}
	return it
}

func TestInlineEditor_EnterSavesAChangedSingleLineField(t *testing.T) {
	r := newEditorRig(t, sampleItem())
	r.begin(fieldAssignee, "")
	r.keys("backspace", "backspace", "backspace", "backspace")
	r.typeText("  sam ")
	r.keys("enter")
	r.wantCalls(`assignee 7 "sam"`)
	if s, _ := r.ed.at(editTarget{1, 7}); s == nil || !s.save.busy() {
		t.Fatalf("the editor must wait for the result, session = %+v", s)
	}
	r.finish(nil)
	if r.ed.active() {
		t.Fatal("a saved edit must close the editor")
	}
}

func TestInlineEditor_UnchangedValueIsNotWritten(t *testing.T) {
	r := newEditorRig(t, sampleItem())
	r.begin(fieldTitle, "")
	r.keys("enter")
	if r.ed.active() {
		t.Fatal("an unchanged edit must close")
	}
	r.begin(fieldNotes, "")
	if cmd := r.ed.clickAway(); cmd != nil || r.ed.active() {
		t.Fatal("click-away on unchanged notes must close without a write")
	}
	r.wantCalls()
}

func TestInlineEditor_EscapeCancelsWithoutSaving(t *testing.T) {
	r := newEditorRig(t, sampleItem())
	r.begin(fieldTitle, "")
	r.typeText(" more")
	r.keys("esc")
	if r.ed.active() {
		t.Fatal("esc must close the editor")
	}
	r.wantCalls()
}

func TestInlineEditor_ClickAwaySavesAChangedValue(t *testing.T) {
	r := newEditorRig(t, sampleItem())
	r.begin(fieldTitle, "")
	r.typeText("!")
	r.ed.clickAway()
	r.wantCalls(`title 7 "Write docs!"`)
}

func TestInlineEditor_NotesTakeNewlinesAndSaveWithCtrlS(t *testing.T) {
	r := newEditorRig(t, sampleItem())
	r.begin(fieldNotes, "")
	r.keys("enter")
	r.typeText("second")
	r.keys("ctrl+s")
	r.wantCalls(`notes 7 "first\nsecond"`)
}

func TestInlineEditor_TitleWrapsAndGrowsAsItIsTyped(t *testing.T) {
	r := newEditorRig(t, sampleItem())
	r.begin(fieldTitle, "")
	r.typeText(" for every command and every flag of the tool")
	lines := r.ed.block(20, rowLimits{ceiling: 10, room: 10}).lines
	if len(lines) < 3 {
		t.Fatalf("a long title must wrap onto several rows, got %d: %q", len(lines), lines)
	}
}

func TestInlineEditor_PastedLineBreaksInATitleBecomeSpaces(t *testing.T) {
	r := newEditorRig(t, sampleItem())
	r.begin(fieldTitle, "")
	r.ed.paste(tea.PasteMsg{Content: " and\r\nmore\ntext"})
	r.keys("ctrl+s")
	r.wantCalls(`title 7 "Write docs and more text"`)
}

func TestInlineEditor_AnOverlongTitlePasteIsNotCut(t *testing.T) {
	r := newEditorRig(t, sampleItem())
	r.begin(fieldTitle, "")
	r.ed.paste(tea.PasteMsg{Content: strings.Repeat("x", domain.MaxTitleLen)})
	s, _ := r.ed.at(editTarget{1, 7})
	if got := len(s.widget.value()); got <= domain.MaxTitleLen {
		t.Fatalf("the title was cut to %d characters, so the domain could not refuse it", got)
	}
}

func TestInlineEditor_RejectedSaveKeepsTheTextAndShowsTheError(t *testing.T) {
	r := newEditorRig(t, sampleItem())
	r.begin(fieldTitle, "")
	r.typeText("!")
	r.keys("enter")
	if !r.finish(errors.New("title is bad")) {
		t.Fatal("the editor must claim the failure of its own save")
	}
	s, ok := r.ed.at(editTarget{1, 7})
	if !ok || s.save.failure() != "title is bad" || s.save.busy() || s.widget.value() != "Write docs!" {
		t.Fatalf("session = %+v", s)
	}
	r.keys("right")
	if s.save.failure() != "" {
		t.Errorf("the refusal %q stayed after typing", s.save.failure())
	}
	r.keys("enter")
	r.wantCalls(`title 7 "Write docs!"`, `title 7 "Write docs!"`)
}

func TestInlineEditor_ASaveThatOutlivesItsEditorIsNoLongerItsOwn(t *testing.T) {
	r := newEditorRig(t, sampleItem())
	r.begin(fieldTitle, "")
	r.typeText("!")
	r.keys("enter")
	r.ed.beginFrame()
	r.ed.endFrame()
	r.begin(fieldNotes, "")
	if r.finish(errors.New("disk full")) {
		t.Error("the closed editor claimed the error of its save, so nobody would see it")
	}
	if r.finish(nil); !r.ed.active() {
		t.Error("the save of a closed editor closed the editor that replaced it")
	}
}

func TestInlineEditor_TakesNoKeysWhileSavingExceptEscWhichCancels(t *testing.T) {
	r := newEditorRig(t, sampleItem())
	r.begin(fieldTitle, "")
	r.typeText("!")
	r.keys("enter")
	r.typeText("zzz")
	r.keys("enter")
	r.wantCalls(`title 7 "Write docs!"`)
	if s, _ := r.ed.at(editTarget{1, 7}); s == nil || s.widget.value() != "Write docs!" {
		t.Fatalf("typing changed the field while it saved: %+v", s)
	}
	r.keys("esc")
	if r.ed.active() {
		t.Fatal("esc while saving must close the editor")
	}
	select {
	case <-r.saves.job.stop:
	default:
		t.Error("esc while saving did not stop the save's checks")
	}
}

func TestInlineEditor_AddingAKeyMovesFromKeyToValue(t *testing.T) {
	r := newEditorRig(t, sampleItem())
	r.begin(fieldMetaKey, "")
	r.typeText("ticket")
	r.keys("enter")
	s, _ := r.ed.at(editTarget{1, 7})
	if s.kind != fieldMetaValue || s.key != "ticket" || !s.adding {
		t.Fatalf("session = %+v", s)
	}
	r.typeText("ENG-1")
	r.keys("enter")
	r.wantCalls(`meta ticket 7 "ENG-1"`)
}

func TestInlineEditor_AnExistingKeyJumpsToItsValue(t *testing.T) {
	r := newEditorRig(t, sampleItem())
	r.begin(fieldMetaKey, "")
	r.typeText("branch")
	r.keys("enter")
	s, _ := r.ed.at(editTarget{1, 7})
	if s.kind != fieldMetaValue || s.adding || s.widget.value() != "main" {
		t.Fatalf("session = %+v", s)
	}
	r.typeText("-2")
	r.keys("enter")
	r.wantCalls(`meta branch 7 "main-2"`)
}

func TestInlineEditor_InvalidNewKeyStaysAtTheKeyStepWithTheDomainMessage(t *testing.T) {
	r := newEditorRig(t, sampleItem())
	r.begin(fieldMetaKey, "")
	r.typeText("Bad Key")
	r.keys("enter")
	s, _ := r.ed.at(editTarget{1, 7})
	want := domain.ValidateMetaKey("Bad Key").Error()
	if s.kind != fieldMetaKey || s.save.failure() != want || want == "" {
		t.Fatalf("session = %+v, want error %q", s, want)
	}
}

func TestInlineEditor_EscapeAtEitherAddStepDropsTheRow(t *testing.T) {
	r := newEditorRig(t, sampleItem())
	r.begin(fieldMetaKey, "")
	r.keys("esc")
	r.begin(fieldMetaKey, "")
	r.typeText("ticket")
	r.keys("enter", "esc")
	if r.ed.active() {
		t.Fatal("esc must drop the row")
	}
	r.wantCalls()
}

func TestInlineEditor_ClickAwayAtTheKeyStepDropsTheRow(t *testing.T) {
	r := newEditorRig(t, sampleItem())
	r.begin(fieldMetaKey, "")
	r.typeText("ticket")
	r.ed.clickAway()
	if r.ed.active() {
		t.Fatal("click-away must drop a row without a value")
	}
	r.wantCalls()
}

func TestInlineEditor_CtrlDRemovesAnExistingKeyOnly(t *testing.T) {
	r := newEditorRig(t, sampleItem())
	r.begin(fieldMetaValue, "branch")
	r.keys("ctrl+d")
	r.wantCalls(`unmeta branch 7 ""`)
	r.finish(nil)
	if r.ed.active() {
		t.Fatal("a removed key must close the editor")
	}

	r.begin(fieldMetaKey, "")
	r.typeText("ticket")
	r.keys("enter", "ctrl+d")
	r.wantCalls(`unmeta branch 7 ""`)
}

func TestInlineEditor_DropsASessionThatIsNoLongerDrawn(t *testing.T) {
	r := newEditorRig(t, sampleItem())
	r.begin(fieldTitle, "")
	r.ed.beginFrame()
	r.ed.endFrame()
	if r.ed.active() {
		t.Fatal("an editor that was not drawn must be dropped")
	}
	r.begin(fieldTitle, "")
	r.ed.beginFrame()
	r.ed.block(20, limitRows(50))
	r.ed.endFrame()
	if !r.ed.active() {
		t.Fatal("a drawn editor must stay open")
	}
}

func TestInlineEditor_BlockFitsTheWidthAndKeepsTheReservedHeightForNotes(t *testing.T) {
	r := newEditorRig(t, sampleItem())
	r.begin(fieldNotes, "")
	r.keys("enter")
	r.typeText("a line that is long enough to need wrapping in a narrow column")
	b := r.ed.block(20, limitRows(50))
	if len(b.lines) != inspectorNotesRows {
		t.Fatalf("notes block has %d rows, want the reserved %d: %q", len(b.lines), inspectorNotesRows, b.lines)
	}
	for _, line := range b.lines {
		if w := textWidth(line); w != 20 {
			t.Fatalf("row %q is %d wide, want 20", line, w)
		}
	}
	if b.cursor < 4 || b.cursor >= len(b.lines) {
		t.Fatalf("cursor row = %d, want it on the wrapped text inside the %d rows", b.cursor, len(b.lines))
	}
}

func TestInlineEditor_NotesBlockNeverExceedsTheRowsOffered(t *testing.T) {
	r := newEditorRig(t, sampleItem())
	r.begin(fieldNotes, "")
	r.ed.paste(tea.PasteMsg{Content: strings.Repeat("x", 10001)})
	b := r.ed.block(20, limitRows(6))
	if len(b.lines) > 6 || b.cursor >= len(b.lines) {
		t.Fatalf("block has %d rows with the cursor on %d, want at most 6", len(b.lines), b.cursor)
	}
}

func TestLineWidget_NeverDrawsWiderThanItsWidth(t *testing.T) {
	th := newTheme(themeDark, nil, cornersRounded)
	long := "claude:ea9e625f-c713-4048-9ef3-09452373c0e3"
	for _, width := range []int{12, 20, 30, 44, 60} {
		w, _ := newLineWidget(th, long, "")
		rows := w.view(width, limitRows(1)).lines
		if got := textWidth(rows[0]); got != width {
			t.Errorf("width %d: the editor row is %d columns wide", width, got)
		}
	}
}

func TestLineWidget_KeepsTheCursorEndVisibleWhenTheValueIsLonger(t *testing.T) {
	th := newTheme(themeDark, nil, cornersRounded)
	long := "claude:ea9e625f-c713-4048-9ef3-09452373c0e3"
	w, _ := newLineWidget(th, long, "")
	row := ansi.Strip(w.view(20, limitRows(1)).lines[0])
	if !strings.Contains(row, "0e3") {
		t.Errorf("the end of the value is not visible: %q", row)
	}
	if strings.Contains(row, "claude:") {
		t.Errorf("the field shows the whole value instead of scrolling it: %q", row)
	}
}
