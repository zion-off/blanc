package tui

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/domain"
)

func fiveItems() *fakeBackend {
	be := newFakeBackend()
	be.seedList("Work", "one", "two", "three", "four", "five")
	be.seedList("Home", "h1")
	be.seedList("Garden", "g1")
	return be
}

func TestVim_MotionsWithCounts(t *testing.T) {
	h := newHarness(t, fiveItems(), nil)
	steps := []struct {
		keys []string
		want string
	}{
		{[]string{"j"}, "two"},
		{[]string{"G"}, "five"},
		{[]string{"g", "g"}, "one"},
		{[]string{"2", "j"}, "three"},
		{[]string{"2", "k"}, "one"},
		{[]string{"3", "G"}, "three"},
	}
	for _, s := range steps {
		h.keys(s.keys...)
		h.clock = h.clock.Add(time.Second)
		if got := h.selectedTitle(); got != s.want {
			t.Fatalf("%v: selected %q, want %q", s.keys, got, s.want)
		}
	}
}

func TestVim_PendingSequenceIsClearedByEscape(t *testing.T) {
	h := newHarness(t, fiveItems(), nil)
	h.keys("3", "d")
	if got := h.m.resolve.pendingText(); got != "3d" {
		t.Fatalf("pending = %q", got)
	}
	h.keys("esc")
	if h.m.resolve.pendingText() != "" {
		t.Fatal("esc must clear the pending input")
	}
}

func TestAdd_PlacementsBelowAboveAndEnd(t *testing.T) {
	be := fiveItems()
	h := newHarness(t, be, nil)
	h.keys("j", "o")
	h.requireText("New item")
	h.typeText("below")
	h.keys("enter")
	h.keys("O")
	h.typeText("above")
	h.keys("enter")
	h.keys("a")
	h.typeText("last")
	h.keys("enter")
	want := []string{"one", "two", "above", "below", "three", "four", "five", "last"}
	if got := be.titles(1); !slices.Equal(got, want) {
		t.Fatalf("titles = %v, want %v", got, want)
	}
	if got := h.selectedTitle(); got != "last" {
		t.Fatalf("selected = %q", got)
	}
}

func TestAdd_EmptyTitleIsRejectedInline(t *testing.T) {
	be := fiveItems()
	h := newHarness(t, be, nil)
	h.keys("a", "enter")
	h.requireText("cannot be empty")
	if len(be.titles(1)) != 5 {
		t.Fatal("nothing should be created")
	}
	h.keys("esc")
	if h.m.ov.modals.open() {
		t.Fatal("esc should close the modal")
	}
}

func TestEdit_TitleIsPrefilled(t *testing.T) {
	be := fiveItems()
	h := newHarness(t, be, nil)
	h.keys("e")
	h.requireText("Edit title")
	h.requireText("one")
	for range len("one") {
		h.send(tea.KeyPressMsg{Code: tea.KeyBackspace})
	}
	h.typeText("Ship it")
	h.keys("enter")
	if got := be.titles(1)[0]; got != "Ship it" {
		t.Fatalf("title = %q", got)
	}
}

func TestModal_EscapeAndCtrlCCancelWithoutSideEffects(t *testing.T) {
	be := fiveItems()
	h := newHarness(t, be, nil)
	before := len(be.calls)
	h.keys("d", "d")
	h.requireText("Delete item")
	h.keys("esc")
	h.keys("e")
	h.typeText("zzz")
	h.send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if h.m.ov.modals.open() {
		t.Fatal("ctrl+c should close the modal")
	}
	for _, c := range be.calls[before:] {
		if strings.HasPrefix(c, "delete") || strings.HasPrefix(c, "update") {
			t.Fatalf("cancelled modals produced a write: %s", c)
		}
	}
}

func TestDelete_SelectionStaysNearTheDeletedRow(t *testing.T) {
	be := fiveItems()
	h := newHarness(t, be, nil)
	h.keys("j", "d", "d")
	h.requireText("Delete “two”?")
	h.keys("n")
	if len(be.titles(1)) != 5 {
		t.Fatal("n must keep the item")
	}
	h.keys("D", "y")
	if got := be.titles(1); !slices.Equal(got, []string{"one", "three", "four", "five"}) {
		t.Fatalf("after delete: %v", got)
	}
	if got := h.selectedTitle(); got != "three" {
		t.Fatalf("selection = %q", got)
	}
}

func TestMoveToList_PickerListsOtherListsAndSelectsTheNeighbour(t *testing.T) {
	be := fiveItems()
	h := newHarness(t, be, nil)
	h.keys("j", "m")
	h.requireText("Move “two” to")
	picker := h.m.ov.modals.top().(*pickerModal)
	if len(picker.options) != 2 || picker.options[0].label != "Home" || picker.options[1].label != "Garden" {
		t.Fatalf("the current list must not be offered: %+v", picker.options)
	}
	h.keys("j", "enter")
	if got := be.titles(3); len(got) != 2 || got[1] != "two" {
		t.Fatalf("Garden = %v", got)
	}
	if got := h.selectedTitle(); got != "three" {
		t.Fatalf("selection should move to the next item, got %q", got)
	}
	h.requireText("Moved to Garden")
}

func TestMoveToList_LastItemSelectsThePreviousOne(t *testing.T) {
	h := newHarness(t, fiveItems(), nil)
	h.keys("G", "m", "enter")
	if got := h.selectedTitle(); got != "four" {
		t.Fatalf("selection = %q", got)
	}
}

func TestDrag_OntoTheSameCardOrNowhereMovesNothing(t *testing.T) {
	be := fiveItems()
	h := newHarness(t, be, nil)
	src := h.regionOf(hitRow, forItem(1))
	before := len(be.calls)
	h.press(src.x+4, src.y)
	h.drag(src.x+4, src.y)
	h.release(src.x+4, src.y)
	h.press(src.x+4, src.y)
	h.drag(119, 35)
	h.release(119, 35)
	for _, c := range be.calls[before:] {
		if strings.HasPrefix(c, "move") {
			t.Fatalf("nothing should move: %v", be.calls[before:])
		}
	}
}

func TestDrag_ReleaseClearsTheDragState(t *testing.T) {
	be := fiveItems()
	h := newHarness(t, be, nil)
	src := h.regionOf(hitRow, forItem(1))
	dst := h.regionOf(hitRow, forItem(6))
	h.press(src.x+4, src.y)
	h.drag(dst.x+4, dst.y)
	if !h.m.drag.draggingItem() {
		t.Fatal("dragging must be active")
	}
	h.release(dst.x+4, dst.y)
	if !h.m.drag.idle() {
		t.Fatalf("drag state not cleared: %+v", *h.m.drag)
	}
}

func TestLive_AMoveBetweenListsElsewhereMovesTheRowWithoutReading(t *testing.T) {
	be := fiveItems()
	h := newHarnessWith(t, be, harnessOpts{view: ViewSpec{Lists: []string{"Work", "Home"}}})
	if _, err := (itemAdapter{be}).MoveToList(context.Background(), h.heldItem(1), 2, domain.PlaceBottom()); err != nil {
		t.Fatal(err)
	}
	be.calls = nil
	h.deliver()
	if len(be.calls) != 0 {
		t.Errorf("calls = %v; the change carries the item, so nothing is read", be.calls)
	}
	if _, held := h.m.ws.cards[1].holds(1); held {
		t.Error("the item stayed in the list it left")
	}
	if rows := h.m.ws.cards[2].all; len(rows) != 2 || rows[1].ID != 1 {
		t.Errorf("rows of Home = %+v, want the item at the bottom", rows)
	}
	if l, _ := h.m.ws.list(2); l.Total() != 2 {
		t.Errorf("Home counts %d items, want 2", l.Total())
	}
}

func TestLoad_AnOlderReadDoesNotOverwriteNewerRows(t *testing.T) {
	h := newHarness(t, fiveItems(), nil)
	cd := h.m.ws.cards[1]
	older, newer := cd.reads.ask(), cd.reads.ask()
	h.send(loadedMsg{req: loadRequest{lists: []listRead{{listID: 1, seq: newer}}}, items: map[int64][]domain.Item{1: {{ID: 1, ListID: 1, Title: "fresh", Status: domain.StatusTodo, Rank: "a0"}}}})
	h.send(loadedMsg{req: loadRequest{lists: []listRead{{listID: 1, seq: older}}}, items: map[int64][]domain.Item{1: {{ID: 77, ListID: 1, Title: "stale", Status: domain.StatusTodo, Rank: "a0"}}}})
	if h.contains("stale") || !h.contains("fresh") {
		t.Fatalf("an older read replaced the rows of a newer one:\n%s", h.screen())
	}
}

func TestLoad_ChangesThatArriveDuringARead(t *testing.T) {
	h := newHarness(t, fiveItems(), nil)
	cd := h.m.ws.cards[1]
	seq := cd.reads.ask()
	snapshot := slices.Clone(cd.all)
	renamed := snapshot[0]
	renamed.Title, renamed.UpdatedAt = "renamed meanwhile", renamed.UpdatedAt.Add(time.Second)
	h.send(changeMsg{change: domain.Change{Entity: domain.EntityItem, Op: domain.OpUpdated, ListID: 1, Ref: "1", Item: &renamed}})
	h.send(changeMsg{change: domain.Change{Entity: domain.EntityItem, Op: domain.OpDeleted, ListID: 1, Ref: "2"}})
	h.send(loadedMsg{req: loadRequest{lists: []listRead{{listID: 1, seq: seq}}}, items: map[int64][]domain.Item{1: snapshot}})
	if !h.contains("renamed meanwhile") || h.contains("two") {
		t.Fatalf("a read taken before two changes undid them:\n%s", h.screen())
	}
}

func TestFilter_NoMatchesExplainsItself(t *testing.T) {
	h := newHarness(t, fiveItems(), nil)
	h.keys("/")
	h.typeText("zzz")
	h.keys("enter")
	h.requireText("No items match")
}

func TestQuit_ReturnsTheQuitMessage(t *testing.T) {
	h := newHarness(t, fiveItems(), nil)
	_, cmd := h.m.Update(keyMsg("q"))
	if cmd == nil {
		t.Fatal("q must return a command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("q must quit")
	}
}

func TestHelp_QClosesTheOverlayInsteadOfQuitting(t *testing.T) {
	h := newHarness(t, fiveItems(), nil)
	h.keys("?")
	h.requireText("Keyboard shortcuts")
	h.keys("q")
	if h.m.ov.modals.open() {
		t.Fatal("q should close the help overlay")
	}
}

func TestPaste_IsNotInterpretedAsCommands(t *testing.T) {
	be := fiveItems()
	h := newHarness(t, be, nil)
	before := len(be.calls)
	h.send(tea.PasteMsg{Content: "dd"})
	if h.m.ov.modals.open() || len(be.calls) != before {
		t.Fatal("a bracketed paste outside a text field must be ignored")
	}
}

func TestPaste_GoesToTheOpenTextFields(t *testing.T) {
	h := newHarness(t, fiveItems(), nil)
	h.keys("a")
	h.send(tea.PasteMsg{Content: "pasted title"})
	if got := h.m.ov.modals.top().(*itemFormModal).titleIn.Value(); got != "pasted title" {
		t.Fatalf("input = %q", got)
	}
	h.keys("esc", "/")
	h.send(tea.PasteMsg{Content: "plan"})
	cd := h.m.ws.focused()
	h.send(filterTickMsg{list: 1, seq: cd.filterSeq})
	if cd.query != "plan" {
		t.Fatalf("filter = %q", cd.query)
	}
	h.keys("esc", "n")
	h.send(tea.PasteMsg{Content: "Garden2"})
	if got := h.m.ov.field.value(); got != "Garden2" {
		t.Fatalf("new list field = %q", got)
	}
}

func TestOverrides_ChangeBehaviourAndHelp(t *testing.T) {
	be := fiveItems()
	h := newHarness(t, be, map[string][]string{nameToggleDone: {"t"}, nameQuit: {"Q"}})
	h.keys("x")
	if be.statusOf("one") != domain.StatusTodo {
		t.Fatal("default x must be gone")
	}
	h.keys("t")
	if be.statusOf("one") != domain.StatusDone {
		t.Fatal("overridden key t must toggle")
	}
	h.keys("?", "/")
	h.typeText("toggle")
	line := h.line(h.rowOf("Toggle done"))
	if !strings.Contains(line, "t ") || strings.Contains(line, "x / space") {
		t.Fatalf("help must list the effective keys, got %q", line)
	}
}
