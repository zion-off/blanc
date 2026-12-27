package tui

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/uistate"
)

func columnTitles(h *harness, status string) []string {
	var out []string
	for _, col := range h.m.ws.board.columns {
		if col.status == status {
			for _, it := range col.rows {
				out = append(out, it.Title)
			}
		}
	}
	return out
}

func focusedColumn(h *harness) (status, selected string) {
	col := h.m.ws.focused()
	it, _ := col.selected()
	return col.status, it.Title
}

func requireColumn(t *testing.T, h *harness, status string, want ...string) {
	t.Helper()
	if got := columnTitles(h, status); !slices.Equal(got, want) {
		t.Fatalf("%s = %v, want %v:\n%s", status, got, want, h.screen())
	}
}

func openBoardHarness(t *testing.T, width int) (*harness, *fakeBackend) {
	t.Helper()
	be := threeLists()
	h := newHarnessWith(t, be, harnessOpts{inspector: true, width: width, height: 50})
	h.keys("f")
	return h, be
}

func TestBoard_SortsEveryListIntoAColumnPerStatus(t *testing.T) {
	h, _ := openBoardHarness(t, 200)
	requireColumn(t, h, domain.StatusTodo, "r1", "h1", "w2", "w1")
	for _, text := range []string{"To do 4", "In progress 0", "Cancelled 0", "Reading", "No notes."} {
		h.requireText(text)
	}
	if h.hasRegion(hitAdd, nil) || h.hasRegion(hitCardHide, nil) {
		t.Fatalf("the board offers adding or card controls:\n%s", h.screen())
	}
}

func TestBoard_MoveKeysChangeTheStatusAndFollowTheItem(t *testing.T) {
	h, be := openBoardHarness(t, 200)
	h.keys("j", "L")
	if got := be.statusOf("h1"); got != domain.StatusInProgress {
		t.Fatalf("status of h1 = %q:\n%s", got, h.screen())
	}
	requireColumn(t, h, domain.StatusInProgress, "h1")
	if status, selected := focusedColumn(h); status != domain.StatusInProgress || selected != "h1" {
		t.Fatalf("focus = %s %q, want in-progress h1", status, selected)
	}
	h.keys("H")
	requireColumn(t, h, domain.StatusTodo, "h1", "r1", "w2", "w1")
}

func TestBoard_ToggleLeavesTheFocusInItsColumn(t *testing.T) {
	h, _ := openBoardHarness(t, 200)
	h.keys("x")
	requireColumn(t, h, domain.StatusDone, "r1")
	if status, selected := focusedColumn(h); status != domain.StatusTodo || selected != "h1" {
		t.Fatalf("focus = %s %q, want todo h1", status, selected)
	}
}

func TestBoard_DraggingAnItemToAColumnSetsItsStatus(t *testing.T) {
	h, be := openBoardHarness(t, 200)
	from := h.regionOf(hitRow, nil)
	done := h.m.ws.board.columns[3].id
	to := h.regionOf(hitCardTop, func(target hitTarget) bool { return target.card == done })
	h.press(from.x+4, from.y+1)
	h.drag(to.x+4, to.y)
	h.release(to.x+4, to.y)
	if got := be.statusOf("w1"); got != domain.StatusDone {
		t.Fatalf("status of w1 after the drag = %q, want done:\n%s", got, h.screen())
	}
	requireColumn(t, h, domain.StatusDone, "w1")
	if status, selected := focusedColumn(h); status != domain.StatusDone || selected != "w1" {
		t.Fatalf("focus = %s %q, want done w1", status, selected)
	}
}

func TestBoard_InspectorOpensAndCloses(t *testing.T) {
	h, _ := openBoardHarness(t, 140)
	col := h.m.ws.focus
	for _, open := range []bool{false, true} {
		h.keys("z")
		if h.m.ws.inspectorShown(col) != open || h.hasRegion(hitInspectorDivider, nil) != open {
			t.Fatalf("inspector shown = %v, want %v:\n%s", !open, open, h.screen())
		}
	}
	h.clickRegion(hitInspectorToggle, nil)
	if h.m.ws.inspectorShown(col) {
		t.Fatalf("the button did not close the inspector:\n%s", h.screen())
	}
}

func TestBoard_InspectorDividerIsDrawnWhereItIsGrabbed(t *testing.T) {
	h, _ := openBoardHarness(t, 140)
	grip := h.regionOf(hitInspectorDivider, nil)
	if got := []rune(h.line(grip.y))[grip.x]; got != '▏' {
		t.Fatalf("column %d holds %q, want the divider:\n%s", grip.x, got, h.screen())
	}
}

func TestBoard_InspectorEditSavesToTheItemsOwnList(t *testing.T) {
	h, be := openBoardHarness(t, 140)
	h.keys("j", "e")
	if !h.m.ov.editor.active() {
		t.Fatalf("the title is not edited in the inspector:\n%s", h.screen())
	}
	h.keys("!", "enter")
	if got, want := be.titles(2), []string{"h1!"}; !slices.Equal(got, want) {
		t.Fatalf("Home = %v, want %v:\n%s", got, want, h.screen())
	}
}

func TestBoard_AnEditSurvivesAStatusChangeMadeElsewhere(t *testing.T) {
	h, be := openBoardHarness(t, 140)
	h.keys("e")
	held := be.sorted(3)[0]
	status := domain.StatusBlocked
	if _, err := (itemAdapter{be}).Update(context.Background(), []domain.Item{held}, domain.ItemPatch{Status: &status}); err != nil {
		t.Fatal(err)
	}
	h.deliver()
	if col, selected := focusedColumn(h); !h.m.ov.editor.active() || col != status || selected != "r1" {
		t.Fatalf("editing = %v, focus = %s %q:\n%s", h.m.ov.editor.active(), col, selected, h.screen())
	}
}

func TestBoard_ShowsTheColumnsThatFitAndReachesTheRest(t *testing.T) {
	h, _ := openBoardHarness(t, 80)
	h.requireText("more ›")
	for range 4 {
		h.keys("l")
	}
	h.requireText("‹ 4 more")
	h.requireText("Cancelled 0")
	h.clickRegion(hitBoardScroll, nil)
	if status, _ := focusedColumn(h); status != domain.StatusDone {
		t.Fatalf("focus = %s, want done:\n%s", status, h.screen())
	}
}

func TestBoard_SearchNarrowsEveryColumn(t *testing.T) {
	h, _ := openBoardHarness(t, 200)
	h.keys("j", "L", "h", "/", "h", "1", "enter")
	requireColumn(t, h, domain.StatusTodo)
	requireColumn(t, h, domain.StatusInProgress, "h1")
	h.keys("esc")
	requireColumn(t, h, domain.StatusTodo, "r1", "w2", "w1")
}

func TestBoard_NeitherAddsNorReorders(t *testing.T) {
	h, be := openBoardHarness(t, 140)
	col := h.m.ws.focus
	for _, key := range []string{"a", "o", "O", "J", "K", "n"} {
		h.keys(key)
		if h.m.ov.modals.open() || h.m.ov.field.active || !(h.m.ws.board != nil) || h.m.ws.focus != col {
			t.Fatalf("%q changed the view:\n%s", key, h.screen())
		}
	}
	if got, want := be.titles(1), []string{"w1", "w2"}; !slices.Equal(got, want) {
		t.Fatalf("Work = %v, want %v", got, want)
	}
}

func TestBoard_ShowsTheListsTheGridShows(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{inspector: true, width: 140, height: 50, view: ViewSpec{Lists: []string{"Work"}}})
	h.keys("f")
	requireColumn(t, h, domain.StatusTodo, "w2", "w1")
	h.clickRegion(hitListsMenu, nil)
	h.keys("j", "space", "esc")
	requireColumn(t, h, domain.StatusTodo, "h1", "w2", "w1")
	h.keys("esc")
	if h.m.ws.board != nil || h.m.ws.focus != 1 || h.m.ws.maxed != 0 || !slices.Equal(h.m.ws.shown, []int64{1, 2}) {
		t.Fatalf("shown on the grid = %v, want Work and Home:\n%s", h.m.ws.shown, h.screen())
	}
}

func TestBoard_UndoTakesWhatWasHiddenLast(t *testing.T) {
	for _, order := range [][]string{{"c", "v", "space", "esc"}, {"v", "space", "esc", "c"}} {
		h, _ := openBoardHarness(t, 200)
		h.keys(order...)
		h.keys("u")
		wantLists, wantColumn := 3, false
		if order[len(order)-1] == "c" {
			wantLists, wantColumn = 2, true
		}
		if got := len(h.m.ws.shown); got != wantLists || slices.Contains(boardStatuses(h), domain.StatusTodo) != wantColumn {
			t.Fatalf("after %v one undo left %d lists and %v", order, got, boardStatuses(h))
		}
		h.keys("u")
		if len(h.m.ws.shown) != 3 || len(boardStatuses(h)) != len(domain.BuiltinStatuses()) {
			t.Fatalf("after %v two undos left %v and %v", order, h.m.ws.shown, boardStatuses(h))
		}
		if h.m.ws.focused() == nil || h.m.ws.focused().status == "" {
			t.Fatalf("after %v the focus left the columns: %d", order, h.m.ws.focus)
		}
	}
}

func TestBoard_HidingEveryListKeepsTheColumns(t *testing.T) {
	h, _ := openBoardHarness(t, 200)
	h.keys("l", "v", "n", "esc")
	if status, _ := focusedColumn(h); status != domain.StatusInProgress {
		t.Fatalf("focus = %s:\n%s", status, h.screen())
	}
	requireColumn(t, h, domain.StatusTodo)
	h.requireText("Lists 0/3")
}

func TestBoard_IdleListsHideThereToo(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{inspector: true, width: 200, height: 50, activity: ActivitySettings{AutoHideAfterDays: 1}})
	h.keys("f")
	h.clock = h.clock.Add(48 * time.Hour)
	h.send(autoHideTickMsg{})
	requireColumn(t, h, domain.StatusTodo)
	h.requireText("Lists 0/3")
}

func TestBoard_OrdersCustomStatusesWithinTheirCategory(t *testing.T) {
	be := threeLists()
	be.statuses = append(be.statuses,
		domain.Status{Key: "shipped", Name: "Shipped", Category: domain.CategoryClosed, Position: 5},
		domain.Status{Key: "review", Name: "Review", Category: domain.CategoryActive, Position: 6},
		domain.Status{Key: "ideas", Name: "Ideas", Category: domain.CategoryOpen, Position: 7},
	)
	h := newHarnessWith(t, be, harnessOpts{inspector: true, width: 200, height: 50})
	h.keys("f")
	var got []string
	for _, col := range h.m.ws.board.columns {
		got = append(got, col.status)
	}
	want := []string{"todo", "ideas", "in-progress", "blocked", "review", "done", "cancelled", "shipped"}
	if !slices.Equal(got, want) {
		t.Fatalf("columns = %v, want %v", got, want)
	}
}

func boardStatuses(h *harness) []string {
	var out []string
	for _, col := range h.m.ws.board.columns {
		out = append(out, col.status)
	}
	return out
}

func TestBoard_HidesAndShowsColumns(t *testing.T) {
	h, _ := openBoardHarness(t, 200)
	all := boardStatuses(h)
	h.keys("c")
	if got := boardStatuses(h); !slices.Equal(got, all[1:]) {
		t.Fatalf("columns after c = %v:\n%s", got, h.screen())
	}
	if status, _ := focusedColumn(h); status != domain.StatusInProgress {
		t.Fatalf("focus = %s, want the next column", status)
	}
	h.requireText("Statuses 4/5")
	h.keys("u")
	if got := boardStatuses(h); !slices.Equal(got, all) {
		t.Fatalf("columns after u = %v:\n%s", got, h.screen())
	}
	h.clickRegion(hitStatusesMenu, nil)
	h.keys("j", "j", "space", "esc")
	if got := boardStatuses(h); slices.Contains(got, domain.StatusBlocked) {
		t.Fatalf("the menu did not hide the column: %v\n%s", got, h.screen())
	}
}

func TestBoard_ChooserHidesEveryColumnAndShowsThemAgain(t *testing.T) {
	h, _ := openBoardHarness(t, 200)
	h.keys("S", "n", "esc")
	h.requireText("No columns shown.")
	h.keys("j", "x", "L")
	h.keys("S", "a", "esc")
	if got := boardStatuses(h); len(got) != len(domain.BuiltinStatuses()) {
		t.Fatalf("columns = %v:\n%s", got, h.screen())
	}
	requireColumn(t, h, domain.StatusTodo, "r1", "h1", "w2", "w1")
}

func TestBoard_MoveKeysSkipHiddenColumns(t *testing.T) {
	h, be := openBoardHarness(t, 200)
	h.keys("l", "c", "h", "L")
	if got := be.statusOf("r1"); got != domain.StatusBlocked {
		t.Fatalf("status of r1 = %q, want blocked:\n%s", got, h.screen())
	}
}

func TestBoard_RemembersHiddenColumns(t *testing.T) {
	prefs := uistate.NewFile(filepath.Join(t.TempDir(), "state.json"))
	for _, keys := range [][]string{{"f", "c"}, {"f"}} {
		h := newHarnessWith(t, threeLists(), harnessOpts{inspector: true, width: 200, height: 50, prefs: prefs})
		h.keys(keys...)
		if got := boardStatuses(h); slices.Contains(got, domain.StatusTodo) {
			t.Fatalf("columns = %v, want To do hidden:\n%s", got, h.screen())
		}
	}
}

func TestBoard_AFailedReadDoesNotMakeTheSelectionFollowNewItems(t *testing.T) {
	be := threeLists()
	h := newHarnessWith(t, be, harnessOpts{inspector: true, width: 140, height: 50, view: ViewSpec{Lists: []string{"Work"}}})
	h.keys("f")
	be.failWith = errors.New("offline")
	h.keys("v", "j", "space", "esc")
	be.failWith = nil
	if _, err := (itemAdapter{be}).Add(context.Background(), 1, domain.PlaceBottom(), []domain.ItemDraft{{Title: "from elsewhere"}}); err != nil {
		t.Fatal(err)
	}
	h.deliver()
	if _, selected := focusedColumn(h); selected != "w2" {
		t.Fatalf("selected = %q, want w2 to stay selected:\n%s", selected, h.screen())
	}
}

func TestBoard_AMaximizedCardStaysThroughIt(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{width: 140, height: 50, activity: ActivitySettings{AutoHideAfterDays: 1}})
	h.keys("z", "f")
	h.clock = h.clock.Add(48 * time.Hour)
	h.send(autoHideTickMsg{})
	h.keys("f")
	if h.m.ws.maxed != 1 || !h.m.ws.isShown(1) || h.m.ws.isShown(2) {
		t.Fatalf("closing the board left maximized %d, shown %v", h.m.ws.maxed, h.m.ws.shown)
	}
}
