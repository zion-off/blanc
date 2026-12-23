package tui

import (
	tea "charm.land/bubbletea/v2"
	"slices"
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/domain"
)

func liftedCard(id int64, titles ...string) *card {
	c := &card{id: cardOf(id), list: domain.ListSummary{List: domain.List{ID: id}}}
	for i, title := range titles {
		c.rows = append(c.rows, domain.Item{ID: id*100 + int64(i), Title: title})
	}
	return c
}

func titlesShown(rows []shownRow) []string {
	var out []string
	for _, r := range rows {
		if r.lifted {
			out = append(out, "["+r.item.Title+"]")
			continue
		}
		out = append(out, r.item.Title)
	}
	return out
}

func liftOf(c *card, index int, over int64, slot int) lift {
	d := dragState{kind: dragItem, active: true, card: c.id, item: c.rows[index].ID, overCard: cardOf(over), overIndex: slot}
	return lift{drag: d, held: c.rows[index], from: index}
}

func TestArrange_AnIdleCardShowsItsRowsUnchanged(t *testing.T) {
	c := liftedCard(1, "a", "b", "c")
	if got := titlesShown(lift{from: -1}.arrange(c)); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("shown = %v", got)
	}
}

func TestArrange_TheLiftedRowLeavesItsPlaceAndSitsInItsSlot(t *testing.T) {
	c := liftedCard(1, "a", "b", "c", "d")
	tests := []struct {
		slot int
		want []string
	}{
		{0, []string{"[a]", "b", "c", "d"}},
		{1, []string{"b", "[a]", "c", "d"}},
		{3, []string{"b", "c", "d", "[a]"}},
	}
	for _, tt := range tests {
		if got := titlesShown(liftOf(c, 0, 1, tt.slot).arrange(c)); !slices.Equal(got, tt.want) {
			t.Errorf("slot %d shows %v, want %v", tt.slot, got, tt.want)
		}
	}
}

func TestArrange_ASourceCardClosesTheGapWhileTheRowIsOverAnotherCard(t *testing.T) {
	src, dst := liftedCard(1, "a", "b", "c"), liftedCard(2, "x", "y")
	d := liftOf(src, 1, 2, 1)
	if got := titlesShown(d.arrange(src)); !slices.Equal(got, []string{"a", "c"}) {
		t.Errorf("source shows %v", got)
	}
	if got := titlesShown(d.arrange(dst)); !slices.Equal(got, []string{"x", "[b]", "y"}) {
		t.Errorf("destination shows %v", got)
	}
}

func TestArrange_ASlotPastTheLastRowLandsAtTheEnd(t *testing.T) {
	c := liftedCard(1, "a", "b")
	if got := titlesShown(liftOf(c, 0, 1, 99).arrange(c)); !slices.Equal(got, []string{"b", "[a]"}) {
		t.Errorf("shown = %v", got)
	}
}

func TestShownCount_CountsTheRowsTheCardShows(t *testing.T) {
	src, dst := liftedCard(1, "a", "b", "c"), liftedCard(2, "x")
	d := liftOf(src, 0, 2, 0)
	if got := []int{len(d.shownItems(src)), len(d.shownItems(dst)), len((lift{from: -1}).shownItems(src))}; !slices.Equal(got, []int{2, 2, 3}) {
		t.Errorf("counts = %v", got)
	}
}

func rowOrder(h *harness, titles ...string) bool {
	ys := make([]int, len(titles))
	for i, title := range titles {
		ys[i] = h.rowOf(title)
	}
	return slices.IsSorted(ys) && len(slices.Compact(slices.Clone(ys))) == len(ys)
}

func movesMade(be *fakeBackend) int {
	n := 0
	for _, c := range be.calls {
		if strings.HasPrefix(c, "move") {
			n++
		}
	}
	return n
}

func TestDrag_TheLiftedRowMakesRoomAndNothingIsSavedBeforeRelease(t *testing.T) {
	be := fiveItems()
	h := newHarnessWith(t, be, harnessOpts{width: 120, height: 42})
	src := h.regionOf(hitRow, forItem(1))
	dst := h.regionOf(hitRow, forItem(3))
	h.press(src.x+4, src.y)
	h.drag(dst.x+4, dst.y)
	if !rowOrder(h, "two", "three", "one", "four") {
		t.Fatalf("rows did not make room for the lifted row:\n%s", h.screen())
	}
	if strings.Contains(h.screen(), "▸") {
		t.Errorf("the drop marker is still drawn:\n%s", h.screen())
	}
	if movesMade(be) != 0 || !slices.Equal(be.titles(1), []string{"one", "two", "three", "four", "five"}) {
		t.Errorf("nothing may be saved before release: calls = %v, titles = %v", be.calls, be.titles(1))
	}
	h.release(dst.x+4, dst.y)
	if got := be.titles(1); !slices.Equal(got, []string{"two", "three", "one", "four", "five"}) {
		t.Errorf("titles after release = %v", got)
	}
}

func TestDrag_TheRowsKeepMakingRoomAsThePointerMovesBack(t *testing.T) {
	be := fiveItems()
	h := newHarness(t, be, nil)
	src := h.regionOf(hitRow, forItem(3))
	h.press(src.x+4, src.y)
	top := h.regionOf(hitRow, forItem(1))
	h.drag(top.x+4, top.y)
	if !rowOrder(h, "three", "one", "two") {
		t.Fatalf("lifted row did not move up:\n%s", h.screen())
	}
	row := h.regionOf(hitRow, forItem(3))
	h.release(row.x+4, row.y)
	if got := be.titles(1); !slices.Equal(got, []string{"three", "one", "two", "four", "five"}) {
		t.Errorf("titles = %v", got)
	}
}

func TestDrag_LeavingEveryCardPutsTheLiftedRowBackAndSavesNothing(t *testing.T) {
	be := fiveItems()
	h := newHarness(t, be, nil)
	src := h.regionOf(hitRow, forItem(1))
	dst := h.regionOf(hitRow, forItem(3))
	h.press(src.x+4, src.y)
	h.drag(dst.x+4, dst.y)
	h.drag(119, 35)
	if !h.m.drag.draggingItem() || !rowOrder(h, "one", "two", "three") {
		t.Fatalf("lifted row did not return to where it was lifted from:\n%s", h.screen())
	}
	h.release(119, 35)
	if movesMade(be) != 0 {
		t.Errorf("calls = %v", be.calls)
	}
}

func TestDrag_ALiftedRowLeavesItsCardForTheCardItIsOver(t *testing.T) {
	be := fiveItems()
	h := newHarness(t, be, nil)
	src := h.regionOf(hitRow, forItem(1))
	dst := h.regionOf(hitRow, forItem(6))
	h.press(src.x+4, src.y)
	h.drag(dst.x+4, dst.y)
	inList := func(list int64) bool {
		return h.hasRegion(hitRow, func(t hitTarget) bool { return t.item == 1 && t.card == cardOf(list) })
	}
	if inList(1) || !inList(2) {
		t.Fatalf("row shown in Work = %v, in Home = %v", inList(1), inList(2))
	}
	if movesMade(be) != 0 {
		t.Errorf("nothing may be saved before release: %v", be.calls)
	}
}

func TestDrag_TheOnlyOtherRowDeletedMidDragDoesNotBreakTheDrop(t *testing.T) {
	be := newFakeBackend()
	be.seedList("A", "a", "b")
	h := newHarness(t, be, nil)
	src := h.regionOf(hitRow, forItem(1))
	over := h.regionOf(hitRow, forItem(2))
	h.press(src.x+4, src.y)
	h.drag(over.x+4, over.y)
	cd := h.m.ws.cards[1]
	cd.rows = slices.DeleteFunc(slices.Clone(cd.rows), func(it domain.Item) bool { return it.ID == 2 })
	h.release(over.x+4, over.y)
	if !h.m.drag.idle() {
		t.Fatalf("drag state not cleared: %+v", *h.m.drag)
	}
}

func TestDrag_TheLiftedItemItselfDeletedMidDragSavesNothing(t *testing.T) {
	be := fiveItems()
	h := newHarness(t, be, nil)
	src := h.regionOf(hitRow, forItem(1))
	over := h.regionOf(hitRow, forItem(3))
	h.press(src.x+4, src.y)
	h.drag(over.x+4, over.y)
	cd := h.m.ws.cards[1]
	cd.rows = slices.DeleteFunc(slices.Clone(cd.rows), func(it domain.Item) bool { return it.ID == 1 })
	h.drag(over.x+4, over.y)
	if h.hasRegion(hitRow, func(t hitTarget) bool { return t.item == 1 }) {
		t.Errorf("a row that no longer exists is still shown:\n%s", h.screen())
	}
	h.release(over.x+4, over.y)
	if movesMade(be) != 0 {
		t.Errorf("calls = %v", be.calls)
	}
}

func TestDrag_TheLiftedRowShowsChangesMadeToItMeanwhile(t *testing.T) {
	be := fiveItems()
	h := newHarness(t, be, nil)
	src := h.regionOf(hitRow, forItem(1))
	over := h.regionOf(hitRow, forItem(3))
	h.press(src.x+4, src.y)
	h.drag(over.x+4, over.y)
	cd := h.m.ws.cards[1]
	cd.rows[cd.indexOf(1)].Title = "renamed"
	h.drag(over.x+4, over.y)
	h.requireText("renamed")
}

func TestDrag_ADropOnTheChipOfAListWithoutACardAppendsToIt(t *testing.T) {
	be := newFakeBackend()
	be.seedList("Work", "w1", "w2")
	be.seedList("Home", "h1")
	h := newHarnessWith(t, be, harnessOpts{view: ViewSpec{Lists: []string{"Work"}}})
	src := h.regionOf(hitRow, forItem(1))
	chip := h.regionOf(hitChip, forList(2))
	h.press(src.x+4, src.y)
	h.drag(chip.x+1, chip.y)
	h.release(chip.x+1, chip.y)
	if got := be.titles(2); !slices.Equal(got, []string{"h1", "w1"}) {
		t.Errorf("Home = %v", got)
	}
}

func TestDrag_ASourceCardScrolledToTheEndStaysFilledWhileItsRowIsOverAnotherCard(t *testing.T) {
	be := newFakeBackend()
	var titles []string
	for i := range 30 {
		titles = append(titles, "task "+itoa(i+1))
	}
	be.seedList("Long", titles...)
	be.seedList("Other", "o1")
	h := newHarnessWith(t, be, harnessOpts{width: 120, height: 24})
	cd := h.m.ws.cards[1]
	cd.scroll(cd.metrics().stack(cd.rows).lines(), cd.rows)
	h.send(tea.WindowSizeMsg{Width: 120, Height: 24})
	src := h.regionOf(hitRow, forList(1))
	hdr := h.regionOf(hitCardHeader, forList(2))
	h.press(src.x+4, src.y)
	h.drag(hdr.x+hdr.w/2, hdr.y)
	if shown := cd.metrics().stack(cd.rows[1:]).lines(); cd.vp.offset+cd.bodyRows > shown {
		t.Errorf("offset %d leaves a blank row: %d lines shown in %d", cd.vp.offset, shown, cd.bodyRows)
	}
}

func TestLift_CardsStayInPlaceWhileAnItemIsDragged(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	before := slices.Clone(h.m.ws.grid.cells)
	src := h.regionOf(hitRow, func(t hitTarget) bool { return t.card == 1 })
	dst := h.regionOf(hitRow, func(t hitTarget) bool { return t.card == 2 })
	h.press(src.x+4, src.y+1)
	h.drag(dst.x+4, dst.y+1)
	during := h.m.ws.grid.cells
	if during[0] != before[0] {
		t.Fatalf("the source card changed during the drag: %+v, was %+v", during[0], before[0])
	}
	if during[1].x != before[1].x || during[1].y != before[1].y || during[1].h <= before[1].h {
		t.Fatalf("the card under the item is %+v, was %+v", during[1], before[1])
	}
}
