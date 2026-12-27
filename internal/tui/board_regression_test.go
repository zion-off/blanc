package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/zion-off/blanc/internal/domain"
)

func TestBoard_TheChooserSurvivesStatusesChangingUnderIt(t *testing.T) {
	be := threeLists()
	be.statuses = append(be.statuses, domain.Status{Key: "review", Name: "Review", Category: domain.CategoryActive, Position: 5})
	h := newHarnessWith(t, be, harnessOpts{inspector: true, width: 200, height: 50})
	h.keys("f", "v")
	for range len(be.statuses) {
		h.keys("j")
	}
	h.m.ws.setStatuses(domain.BuiltinStatuses()[:3])
	h.send(toastExpiredMsg{})
	h.keys("space", "esc")
	if got, want := boardStatuses(h), []string{"todo", "in-progress", "blocked"}; !slices.Equal(got, want) {
		t.Fatalf("columns = %v, want %v:\n%s", got, want, h.screen())
	}
}

func TestBoard_AFailedMoveIsNotFollowedLater(t *testing.T) {
	h, be := openBoardHarness(t, 200)
	h.keys("j")
	be.failWith = errors.New("refused")
	h.keys("L")
	be.failWith = nil
	if h.m.ws.board.follow != (followedItem{}) {
		t.Fatalf("still following %+v after the move failed", h.m.ws.board.follow)
	}
}

func TestBoard_TheBarFitsANarrowTerminal(t *testing.T) {
	for _, width := range []int{40, 50, 60, 80, 110} {
		h, _ := openBoardHarness(t, width)
		h.keys("c")
		bar := h.line(0)
		if got := ansi.StringWidth(bar); got != width {
			t.Fatalf("bar is %d wide on %d columns: %q", got, width, bar)
		}
		if !h.hasRegion(hitListsMenu, nil) || !h.hasRegion(hitStatusesMenu, nil) {
			t.Fatalf("a menu is missing on %d columns: %q", width, bar)
		}
	}
}

func TestBoard_ShowAllKeepsTheFocus(t *testing.T) {
	h, _ := openBoardHarness(t, 200)
	h.keys("c", "S", "a", "esc")
	if status, _ := focusedColumn(h); status != domain.StatusInProgress {
		t.Fatalf("focus = %s, want it to stay on in-progress:\n%s", status, h.screen())
	}
}

func TestBoard_MetadataAdviceNamesTheBoardsInspector(t *testing.T) {
	h, _ := openBoardHarness(t, 140)
	h.keys("z", "M")
	h.requireText("open the inspector")
	narrow, _ := openBoardHarness(t, 60)
	narrow.keys("M")
	narrow.requireText("Widen the terminal")
}

func TestBoard_AWideSavedInspectorLeavesTwoColumns(t *testing.T) {
	h, _ := openBoardHarness(t, 160)
	h.m.ws.split.width = 110
	h.send(toastExpiredMsg{})
	if got := len(h.m.ws.visibleCards()); got < minBoardColumns {
		t.Fatalf("%d columns beside the inspector:\n%s", got, h.screen())
	}
}

func TestBoard_ADropSlotIsOnScreenInAScrolledColumn(t *testing.T) {
	be := threeLists()
	for range 30 {
		be.appendItem(1, "finished")
	}
	for i := len(be.items) - 30; i < len(be.items); i++ {
		be.items[i].Status = domain.StatusDone
	}
	h := newHarnessWith(t, be, harnessOpts{inspector: true, width: 200, height: 20})
	h.keys("f", "l", "l", "l", "G")
	done := h.m.ws.focused()
	if done.vp.offset == 0 {
		t.Fatalf("the column did not scroll:\n%s", h.screen())
	}
	if slot := firstRowOnScreen(done); done.metrics().stack(done.rows).top(slot) < done.vp.offset {
		t.Fatalf("slot %d is above the view", slot)
	}
}

func TestBoard_HasNoInspectorButtonWithNoRoomForOne(t *testing.T) {
	h, _ := openBoardHarness(t, 70)
	if h.hasRegion(hitInspectorToggle, nil) {
		t.Fatalf("the button does nothing here:\n%s", h.screen())
	}
}

func TestBoard_AKeyOverrideForTheFeedStillApplies(t *testing.T) {
	h := newHarness(t, threeLists(), map[string][]string{"feed": {"F"}})
	h.keys("F")
	if h.m.ws.board == nil {
		t.Fatalf("F did not open the board:\n%s", h.screen())
	}
}

func TestBoard_ActionsOnAListDoNothingOnAColumn(t *testing.T) {
	h, be := openBoardHarness(t, 140)
	for _, kind := range []actionKind{actRenameList, actDeleteList, actArchiveList, actAssignList, actListActions, actToggleAutoHide, actAddEnd} {
		h.run(h.m.ctl.performItems(action{Kind: kind}))
		cmd, _ := h.m.ctl.performLists(action{Kind: kind})
		h.run(cmd)
	}
	if h.m.ov.modals.open() || len(be.lists) != 3 {
		t.Fatalf("a list action reached a column:\n%s", h.screen())
	}
}

func TestBoard_BarClicksLandOnWhatIsDrawn(t *testing.T) {
	for _, width := range []int{100, 200} {
		h, _ := openBoardHarness(t, width)
		line := h.line(0)
		for kind, label := range map[hitKind]string{hitListsMenu: "Lists 3/3", hitStatusesMenu: "Statuses 5/5", hitInspectorToggle: "Inspector"} {
			button := h.regionOf(kind, nil)
			if under := ansi.Cut(line, button.x, button.x+button.w); !strings.Contains(under, label) {
				t.Fatalf("on %d columns the region of %q covers %q: %q", width, label, under, line)
			}
		}
		h.clickRegion(hitStatusesMenu, nil)
		h.requireText("Columns on the board")
		h.keys("esc")
		button := h.regionOf(hitInspectorToggle, nil)
		h.click(button.x+button.w-1, button.y)
		if !h.m.ws.inspectorHidden {
			t.Fatalf("the right edge of the inspector button missed it:\n%s", h.screen())
		}
	}
}

func TestBoard_TogglingTheInspectorWithNoRoomChangesNothing(t *testing.T) {
	h, _ := openBoardHarness(t, 60)
	h.keys("z")
	if h.m.ws.inspectorHidden {
		t.Fatal("the inspector was closed where it cannot show")
	}
	h.requireText("Widen the terminal")
}

func TestBoard_CentersDialogsOnTheTerminal(t *testing.T) {
	h, _ := openBoardHarness(t, 200)
	h.keys("l", "c", "c", "c", "c", "h")
	if got := len(boardStatuses(h)); got != 1 {
		t.Fatalf("%d columns, want one wide one", got)
	}
	for _, key := range []string{"S", "v", "D"} {
		h.keys("z", "z", key)
		box := h.m.modalRect()
		cell, _ := h.m.ws.cellFor(h.m.ws.focus)
		if box.w > cell.w || box.x != (200-box.w)/2 {
			t.Fatalf("%q opened a dialog at %+v over a column %+v:\n%s", key, box, cell, h.screen())
		}
		h.keys("esc")
	}
}

func TestChooserEntry_SharesTheRowBetweenALongNameAndAssignee(t *testing.T) {
	long := strings.Repeat("a", 80)
	for _, entry := range []chooserEntry{
		{name: "Website", assignee: "@" + long, meta: "0/1"},
		{name: long, assignee: "@zion", meta: "0/1"},
		{name: long, assignee: "@" + long, meta: "0/1"},
		{name: long, meta: "0/1"},
	} {
		name, meta := entry.columns(40)
		if got := ansi.StringWidth(name + " " + meta); got != 41 {
			t.Errorf("row is %d wide: %q %q", got, name, meta)
		}
		if !strings.HasPrefix(name, entry.name[:7]) || entry.assignee != "" && !strings.HasPrefix(meta, entry.assignee[:5]) {
			t.Errorf("a side was cut away: %q %q", name, meta)
		}
	}
}

func TestGrid_InspectorBesideTheCardsFollowsTheFocus(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{inspector: true, width: 160, height: 40})
	for _, want := range []struct {
		key  string
		item int64
	}{{"", 1}, {"l", 3}} {
		if want.key != "" {
			h.keys(want.key)
		}
		if !h.hasRegion(hitInspectorTitle, forItem(want.item)) {
			t.Fatalf("the inspector does not show item %d:\n%s", want.item, h.screen())
		}
	}
	h.keys("e")
	if !h.m.ov.editor.active() || h.m.ov.modals.open() {
		t.Fatalf("the title is not edited in the inspector:\n%s", h.screen())
	}
	h.keys("!", "enter")
	if got, want := h.be.titles(2), []string{"h1!"}; !slices.Equal(got, want) {
		t.Fatalf("Home = %v, want %v:\n%s", got, want, h.screen())
	}
}

func TestGrid_InspectorTogglesByKeyAndButtonAndIsSharedWithTheBoard(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{inspector: true, width: 160, height: 40})
	h.keys("t")
	if h.hasRegion(hitInspectorDivider, nil) {
		t.Fatalf("t did not close the inspector:\n%s", h.screen())
	}
	h.keys("f")
	if h.hasRegion(hitInspectorDivider, nil) {
		t.Fatalf("the board opened the closed inspector:\n%s", h.screen())
	}
	h.keys("f")
	h.clickRegion(hitInspectorToggle, nil)
	if !h.hasRegion(hitInspectorDivider, nil) {
		t.Fatalf("the button did not open it:\n%s", h.screen())
	}
}

func TestGrid_InspectorIsResizedByItsDivider(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{inspector: true, width: 160, height: 40})
	grip := h.regionOf(hitInspectorDivider, nil)
	h.press(grip.x, grip.y+3)
	h.drag(grip.x-10, grip.y+3)
	h.release(grip.x-10, grip.y+3)
	if moved := h.regionOf(hitInspectorDivider, nil); moved.x != grip.x-10 {
		t.Fatalf("divider at %d, want %d:\n%s", moved.x, grip.x-10, h.screen())
	}
}

func TestGrid_CentersTheListsDialogOnTheTerminal(t *testing.T) {
	for _, open := range []bool{true, false} {
		h := newHarnessWith(t, threeLists(), harnessOpts{inspector: open, width: 200, height: 50})
		h.keys("v")
		box := h.m.modalRect()
		if box.x != (200-box.w)/2 || box.y != (50-box.h)/2 {
			t.Fatalf("inspector open %v: the dialog is at %+v:\n%s", open, box, h.screen())
		}
	}
}

func TestGrid_HasNoInspectorUntilAFullCardFitsBesideIt(t *testing.T) {
	for width, want := range map[int]bool{80: false, 88: false, 89: true, 120: true} {
		h := newHarnessWith(t, threeLists(), harnessOpts{inspector: true, width: width, height: 30})
		if got := h.hasRegion(hitInspectorDivider, nil); got != want || h.hasRegion(hitInspectorToggle, nil) != want {
			t.Fatalf("inspector on %d columns = %v, want %v:\n%s", width, got, want, h.screen())
		}
		if cell, _ := h.m.ws.cellFor(h.m.ws.focus); cell.w < minCardWidth {
			t.Fatalf("card is %d wide on %d columns", cell.w, width)
		}
	}
}

func TestGrid_DoubleClickEditsTheTitleInTheInspector(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{inspector: true, width: 160, height: 40})
	row := h.regionOf(hitRow, forItem(1))
	h.click(row.x+4, row.y+1)
	h.click(row.x+4, row.y+1)
	if h.m.ws.maxed != noCard || !h.m.ov.editor.active() {
		t.Fatalf("maximized = %d, editing = %v:\n%s", h.m.ws.maxed, h.m.ov.editor.active(), h.screen())
	}
}

func TestGrid_AnItemDraggedOverTheInspectorStaysWhereItWas(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{inspector: true, width: 160, height: 40})
	row := h.regionOf(hitRow, forItem(1))
	pane := h.regionOf(hitInspectorPane, nil)
	h.press(row.x+4, row.y+1)
	h.drag(pane.x+pane.w/2, row.y+1)
	h.release(pane.x+pane.w/2, row.y+1)
	if got, want := h.be.titles(1), []string{"w1", "w2"}; !slices.Equal(got, want) {
		t.Fatalf("Work = %v, want %v", got, want)
	}
}

func TestGrid_TheInspectorWorksWhileTheCardsAreScrolled(t *testing.T) {
	h := newHarnessWith(t, manyLists(8), harnessOpts{inspector: true, width: 160, height: 24})
	before := h.regionOf(hitInspectorStatus, nil)
	h.keys("8")
	if h.m.ws.scrollY == 0 {
		t.Fatalf("the grid did not scroll:\n%s", h.screen())
	}
	after := h.regionOf(hitInspectorStatus, nil)
	if after.y != before.y {
		t.Fatalf("the pane scrolled from row %d to %d:\n%s", before.y, after.y, h.screen())
	}
	h.clickRegion(hitInspectorStatus, nil)
	if h.m.ov.popover == nil {
		t.Fatalf("the status of the pane did not open:\n%s", h.screen())
	}
}

func TestGrid_ALiveChangeKeepsTheEditInTheInspector(t *testing.T) {
	be := threeLists()
	h := newHarnessWith(t, be, harnessOpts{inspector: true, width: 160, height: 40})
	h.keys("e")
	h.typeText(" typed")
	if _, err := (itemAdapter{be}).Add(context.Background(), 1, domain.PlaceTop(), []domain.ItemDraft{{Title: "above"}}); err != nil {
		t.Fatal(err)
	}
	h.deliver()
	if !h.m.ov.editor.active() || h.m.ov.editor.s.widget.value() != "w1 typed" {
		t.Fatalf("the edit was thrown away:\n%s", h.screen())
	}
}

func TestGrid_AutoHideSparesTheListBeingEdited(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{inspector: true, width: 160, height: 40, activity: ActivitySettings{AutoHideAfterDays: 1}})
	h.keys("e")
	h.clock = h.clock.Add(48 * time.Hour)
	h.send(autoHideTickMsg{})
	if !slices.Equal(h.m.ws.shown, []int64{1}) || !h.m.ov.editor.active() {
		t.Fatalf("shown = %v, editing = %v:\n%s", h.m.ws.shown, h.m.ov.editor.active(), h.screen())
	}
}

func TestGrid_TheListsDialogCutsALongAssignee(t *testing.T) {
	be := threeLists()
	be.lists[0].Assignee = strings.Repeat("a", 90)
	h := newHarness(t, be, nil)
	h.keys("v")
	h.requireText("Work")
	h.requireText("@aaa")
	h.requireText("… · 0/2")
}
