package tui

import (
	"slices"
	"testing"
)

func TestComputeGrid_ColumnsFollowWidthAndNeverSqueeze(t *testing.T) {
	cases := []struct {
		name         string
		w, h, n      int
		wantCols     int
		wantScrollbr bool
	}{
		{"80 wide fits one column", 80, 23, 6, 1, true},
		{"120 wide fits two columns", 120, 35, 6, 2, false},
		{"200 wide fits four columns", 200, 49, 6, 4, false},
		{"narrow 60 stays one column", 60, 20, 3, 1, true},
		{"98 wide is two columns", 98, 40, 4, 2, false},
		{"fewer cards than columns", 200, 49, 2, 2, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := computeGrid(tc.w, tc.h, tc.n, fixedHeights(slices.Repeat([]int{16}, tc.n)...), nil)
			if g.cols != tc.wantCols {
				t.Fatalf("cols = %d, want %d", g.cols, tc.wantCols)
			}
			if len(g.cells) != tc.n {
				t.Fatalf("cells = %d, want %d", len(g.cells), tc.n)
			}
			for i, c := range g.cells {
				if c.w < minCardWidth && tc.w >= minCardWidth {
					t.Errorf("cell %d width %d below minimum %d", i, c.w, minCardWidth)
				}
				if c.h < minCardHeight {
					t.Errorf("cell %d height %d below minimum %d", i, c.h, minCardHeight)
				}
			}
		})
	}
}

func fixedHeights(heights ...int) cardHeight {
	return func(i, _ int) int { return heights[i] }
}

func TestComputeGrid_CardsFillTheFirstColumnWithRoomThenTheShortest(t *testing.T) {
	g := computeGrid(120, 45, 5, fixedHeights(30, 20, 10, 30, 12), nil)
	if want := []int{0, 1, 0, 1, 0}; !slices.Equal(g.columns, want) {
		t.Fatalf("columns = %v, want %v", g.columns, want)
	}
	if got, want := g.cells[2].y, g.cells[0].y+30+gridGapY; got != want {
		t.Fatalf("the third card starts at %d, want %d", got, want)
	}
	if want := gridMarginY + 30 + gridGapY + 10 + gridGapY + 12 + gridMarginY; g.contentH != want {
		t.Fatalf("content height = %d, want %d", g.contentH, want)
	}
}

func TestPacking_CardsStayInTheirColumnsUntilKeepingThemCostsScrolling(t *testing.T) {
	heights := []int{10, 12, 10}
	slots := []cardSlot{{id: 1, loaded: true}, {id: 2, loaded: true}, {id: 3, loaded: true}}
	var p packing
	request := packRequest{areaW: 120, areaH: 30, slots: slots, height: func(i, _ int) int { return heights[i] }}
	arrange := func() []int {
		g, _ := p.arrange(request)
		return g.columns
	}
	first := []int{0, 0, 1}
	if got := arrange(); !slices.Equal(got, first) {
		t.Fatalf("columns = %v, want %v", got, first)
	}
	heights[0] = 14
	if got := arrange(); !slices.Equal(got, first) {
		t.Fatalf("a small change moved cards: %v", got)
	}
	heights[0] = 30
	if got, want := arrange(), []int{0, 1, 1}; !slices.Equal(got, want) {
		t.Fatalf("columns = %v, want %v", got, want)
	}
}

func TestPacking_HeldCardsOnlyGrowUnderTheDraggedItem(t *testing.T) {
	heights := []int{20, 10}
	var p packing
	request := packRequest{areaW: 120, areaH: 40, slots: []cardSlot{{id: 1}, {id: 2}}, height: func(i, _ int) int { return heights[i] }}
	p.arrange(request)
	heights = []int{16, 14}
	request.held, request.over = true, 2
	g, _ := p.arrange(request)
	if g.cells[0].h != 20 || g.cells[1].h != 14 {
		t.Fatalf("heights = %d and %d, want 20 and 14", g.cells[0].h, g.cells[1].h)
	}
}

func TestComputeGrid_ScrollbarShrinksTheAreaByOneColumn(t *testing.T) {
	g := computeGrid(80, 22, 6, fixedHeights(slices.Repeat([]int{10}, 6)...), nil)
	if !g.scrollbar {
		t.Fatalf("expected a scrollbar when content %d exceeds the area", g.contentH)
	}
	last := g.cells[len(g.cells)-1]
	if last.x+last.w > 79 {
		t.Fatalf("cards overlap the scrollbar column: right edge %d", last.x+last.w)
	}
}

func TestComputeGrid_CellsDoNotOverlapAndHaveOneColumnGap(t *testing.T) {
	g := computeGrid(200, 49, 8, fixedHeights(slices.Repeat([]int{10}, 8)...), nil)
	for i := 1; i < g.cols; i++ {
		prev, cur := g.tracks[i-1], g.tracks[i]
		if cur.x-(prev.x+prev.w) != gridGapX {
			t.Errorf("gap between cell %d and %d is %d, want %d", i-1, i, cur.x-(prev.x+prev.w), gridGapX)
		}
	}
	last := g.tracks[g.cols-1]
	if last.x+last.w+gridMarginX != 200 {
		t.Errorf("row does not fill the width: right edge %d", last.x+last.w)
	}
}

func TestComputeGrid_EmptyOrDegenerateAreas(t *testing.T) {
	for _, tc := range [][3]int{{0, 10, 3}, {80, 0, 3}, {80, 24, 0}} {
		if g := computeGrid(tc[0], tc[1], tc[2], nil, nil); len(g.cells) != 0 {
			t.Errorf("computeGrid%v produced %d cells", tc, len(g.cells))
		}
	}
}

func TestScrollHelpers(t *testing.T) {
	if got := clampScroll(50, 40, 20); got != 20 {
		t.Errorf("clampScroll past end = %d, want 20", got)
	}
	if got := clampScroll(-3, 40, 20); got != 0 {
		t.Errorf("clampScroll negative = %d, want 0", got)
	}
	if got := clampScroll(5, 10, 20); got != 0 {
		t.Errorf("clampScroll with content shorter than area = %d, want 0", got)
	}
	cell := rect{0, 30, 46, 10}
	if got := scrollToShow(0, cell, 20); got != 30+10+gridMarginY-20 {
		t.Errorf("scrollToShow below = %d", got)
	}
	if got := scrollToShow(35, cell, 20); got != 30-gridMarginY {
		t.Errorf("scrollToShow above = %d", got)
	}
	if got := scrollToShow(25, cell, 20); got != 25 {
		t.Errorf("scrollToShow visible = %d, want unchanged 25", got)
	}
}

func TestCardLimit_OnlyALoneCardMayFillTheArea(t *testing.T) {
	if got, want := cardLimit(42, 1), 40; got != want {
		t.Errorf("one card: limit = %d, want %d", got, want)
	}
	if got, want := cardLimit(42, 2), 30; got != want {
		t.Errorf("two cards: limit = %d, want %d", got, want)
	}
}
