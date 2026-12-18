package tui

import "testing"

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
			g := computeGrid(tc.w, tc.h, tc.n)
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

func TestComputeGrid_EqualHeightRowsShareTheAreaAroundTheGap(t *testing.T) {
	g := computeGrid(120, 36, 4)
	if g.rows != 2 || g.cardH != 16 || g.contentH != 2*gridMarginY+2*16+gridGapY || g.scrollbar {
		t.Fatalf("got rows=%d cardH=%d contentH=%d scrollbar=%v", g.rows, g.cardH, g.contentH, g.scrollbar)
	}
	for i, c := range g.cells {
		if c.h != g.cardH {
			t.Errorf("cell %d height %d differs from row height %d", i, c.h, g.cardH)
		}
	}
}

func TestComputeGrid_ScrollbarShrinksTheAreaByOneColumn(t *testing.T) {
	g := computeGrid(80, 22, 6)
	if !g.scrollbar {
		t.Fatalf("expected a scrollbar when content %d exceeds the area", g.contentH)
	}
	last := g.cells[len(g.cells)-1]
	if last.x+last.w > 79 {
		t.Fatalf("cards overlap the scrollbar column: right edge %d", last.x+last.w)
	}
}

func TestComputeGrid_CellsDoNotOverlapAndHaveOneColumnGap(t *testing.T) {
	g := computeGrid(200, 49, 8)
	for i := 1; i < g.cols; i++ {
		prev, cur := g.cells[i-1], g.cells[i]
		if cur.x-(prev.x+prev.w) != gridGapX {
			t.Errorf("gap between cell %d and %d is %d, want %d", i-1, i, cur.x-(prev.x+prev.w), gridGapX)
		}
	}
	last := g.cells[g.cols-1]
	if last.x+last.w+gridMarginX != 200 {
		t.Errorf("row does not fill the width: right edge %d", last.x+last.w)
	}
}

func TestComputeGrid_EmptyOrDegenerateAreas(t *testing.T) {
	for _, tc := range [][3]int{{0, 10, 3}, {80, 0, 3}, {80, 24, 0}} {
		if g := computeGrid(tc[0], tc[1], tc[2]); len(g.cells) != 0 {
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
