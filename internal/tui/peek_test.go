package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

const longTitle = "Investigate why the nightly export job silently skips archived projects when the owner has been removed from the workspace, which also leaves their scheduled reports and saved filters behind, and then re-added"

func peekHarness(t *testing.T) *harness {
	t.Helper()
	be := newFakeBackend()
	be.seedList("Work", longTitle, "short")
	h := newHarnessWith(t, be, harnessOpts{width: 60, height: 40})
	cd := h.m.ws.focused()
	cd.rows[0].Notes = "Reproduce with the staging workspace first.\nThe job logs nothing when it skips."
	cd.rows[0].Assignee = "sam"
	cd.rows[0].Meta = domain.Meta{"ticket": "OPS-4417"}
	return h
}

func TestPeek_TheKeyShowsEveryFieldExceptTheMetadata(t *testing.T) {
	h := peekHarness(t)
	if h.contains("re-added") {
		t.Fatalf("the row already shows the whole title:\n%s", h.screen())
	}
	h.keys("I")
	if h.m.ov.peek == nil {
		t.Fatal("the peek did not open")
	}
	for _, want := range []string{"nightly export", "re-added", "STATUS", "To do", "ASSIGNEE", "@sam", "UPDATED", "LIST", "Work", "Reproduce with the staging workspace", "logs nothing when it skips"} {
		if !h.contains(want) {
			t.Errorf("the peek does not show %q:\n%s", want, h.screen())
		}
	}
	if h.contains("OPS-4417") || h.contains("ticket") {
		t.Errorf("the peek shows metadata:\n%s", h.screen())
	}
}

func TestPeek_AnItemWithoutNotesOrAssigneeSaysSo(t *testing.T) {
	h := peekHarness(t)
	h.keys("j", "I")
	h.requireText("No notes.")
	h.requireText(unassignedLabel)
}

func TestPeek_AnyKeyClosesItAndDoesNothingElse(t *testing.T) {
	h := peekHarness(t)
	h.keys("I")
	h.keys("x")
	if h.m.ov.peek != nil {
		t.Fatal("the peek is still open")
	}
	if got := h.m.ws.focused().rows[0].Status; got != domain.StatusTodo {
		t.Errorf("the key that closed the peek also acted on the item: status = %q", got)
	}
}

func TestPeek_AClickClosesItWithoutPressingWhatIsUnderIt(t *testing.T) {
	h := peekHarness(t)
	h.keys("I")
	row := h.regionOf(hitRow, forItem(2))
	h.click(row.x+4, row.y)
	if h.m.ov.peek != nil {
		t.Fatal("the peek is still open")
	}
	if got := h.selectedTitle(); got != longTitle {
		t.Errorf("the click moved the selection to %q", got)
	}
}

func TestPeek_ShowsChangesMadeWhileItIsOpen(t *testing.T) {
	h := peekHarness(t)
	h.keys("I")
	h.m.ws.focused().rows[0].Notes = "Replaced by someone else."
	h.drag(0, 0)
	h.requireText("Replaced by someone else.")
	if h.contains("Reproduce with the staging") {
		t.Errorf("the peek still shows the old notes:\n%s", h.screen())
	}
}

func TestPeek_ClosesWhenItsItemIsGone(t *testing.T) {
	h := peekHarness(t)
	h.keys("I")
	cd := h.m.ws.focused()
	cd.rows = slices.DeleteFunc(slices.Clone(cd.rows), func(it domain.Item) bool { return it.ID == 1 })
	h.drag(0, 0)
	if h.m.ov.peek != nil {
		t.Error("the peek stayed open for a deleted item")
	}
}

func testFacts(item domain.Item) peekFacts {
	return peekFacts{item: item, status: domain.Status{Key: "todo", Name: "To do"}, list: "Work", now: time.Now()}
}

func newTestPeek(anchor rect) *itemPeek {
	return newItemPeek(newTheme(themeDark, nil, cornersSquare), 1, 1, anchor)
}

func TestPeek_LongTitlesAndNotesAreCutWithAnEllipsis(t *testing.T) {
	p := newTestPeek(rect{x: 0, y: 2, w: 40, h: 1})
	long := strings.Repeat("word ", 300)
	p.place(120, 80, testFacts(domain.Item{Title: long, Notes: long}))
	text := strings.Join(p.rows, "\n")
	if got := strings.Count(text, "…"); got != 2 {
		t.Errorf("%d lines end in an ellipsis, want one for the title and one for the notes", got)
	}
}

func TestPeek_TheBoxStaysOnTheScreenAndMovesAboveARowNearTheBottom(t *testing.T) {
	p := newTestPeek(rect{x: 100, y: 38, w: 40, h: 1})
	p.place(120, 40, testFacts(domain.Item{Title: longTitle, Notes: "notes"}))
	if p.box.x+p.box.w > 120 || p.box.y+p.box.h > 40 || p.box.y >= p.anchor.y {
		t.Errorf("box = %+v for an anchor at the bottom right", p.box)
	}
}

func TestPeek_IsTheOnlyActionOnItsKey(t *testing.T) {
	var holders []string
	for _, s := range actionSpecs {
		if slices.Contains(s.keys, "I") {
			holders = append(holders, s.name)
		}
	}
	if !slices.Equal(holders, []string{namePeek}) {
		t.Errorf("actions bound to I = %v", holders)
	}
}

func TestPeek_OnAShortTerminalTheNotesGiveWayAndTheFrameKeepsItsHeight(t *testing.T) {
	be := newFakeBackend()
	be.seedList("Work", longTitle, "short")
	h := newHarnessWith(t, be, harnessOpts{width: 100, height: 14})
	h.m.ws.focused().rows[0].Notes = strings.Repeat("a line of notes\n", 12)
	h.keys("I")
	if h.m.ov.peek == nil {
		t.Fatal("the peek did not open")
	}
	if got := len(strings.Split(h.m.frame, "\n")); got != 14 {
		t.Errorf("the frame has %d lines on a 14-line terminal:\n%s", got, h.screen())
	}
	if p := h.m.ov.peek; p.box.y < 0 || p.box.y+p.box.h > 14 {
		t.Errorf("box = %+v", p.box)
	}
}

func TestPeek_TheMouseStillHoversAndScrollsWhileItIsOpen(t *testing.T) {
	h := peekHarness(t)
	h.keys("I")
	row := h.regionOf(hitRow, forItem(2))
	h.hoverAt(row.x+4, row.y)
	if got := h.m.hover; got.kind != hitRow || got.item != 2 {
		t.Errorf("hover = %+v, want the second row", got)
	}
	h.wheel(row.x+4, row.y, true)
	if h.m.ov.peek == nil {
		t.Error("scrolling closed the peek")
	}
}

func TestPeek_NotesAreCappedAtTheirOwnLimit(t *testing.T) {
	p := newTestPeek(rect{x: 0, y: 2, w: 60, h: 1})
	notes := strings.Repeat("line\n", 30)
	p.place(120, 80, testFacts(domain.Item{Title: "t", Notes: notes}))
	if got := strings.Count(strings.Join(p.rows, "\n"), "line"); got != peekMaxNotes {
		t.Errorf("%d note lines shown, want %d", got, peekMaxNotes)
	}
}
