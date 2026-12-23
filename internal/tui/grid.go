package tui

import "slices"

const (
	minCardWidth  = 46
	minCardHeight = 8
	cardHeightPct = 75
	cardPadX      = 2
	cardPadY      = 1
	cardHeaderGap = 0
	gridMarginX   = 2
	gridMarginY   = 1
	gridGapX      = 2
	gridGapY      = 1
	inspectorWide = 36
	listMinWidth  = 40
	inspectorMin  = listMinWidth + inspectorWide
)

// gridSpec places cards in columns of one width, each card under the one
// above it in its column.
type gridSpec struct {
	cols      int
	contentH  int
	tracks    []rect
	columns   []int
	cells     []rect
	scrollbar bool
}

// cardHeight is how tall card i is when it is w columns wide.
type cardHeight func(i, w int) int

// cardLimit is the tallest a card may be. It leaves room to see what is
// stacked with it, unless it is the only card.
func cardLimit(areaH, n int) int {
	limit := areaH - 2*gridMarginY
	if n > 1 {
		limit = limit * cardHeightPct / 100
	}
	return limit
}

// computeGrid lays out n cards. Card i goes to column keep[i], or, when keep
// does not fit the grid, to the first column it fits in without scrolling,
// and failing that to the column that is shortest so far.
func computeGrid(areaW, areaH, n int, height cardHeight, keep []int) gridSpec {
	if n == 0 || areaW <= 0 || areaH <= 0 {
		return gridSpec{}
	}
	g := layoutGrid(areaW, areaH, n, height, keep)
	if g.contentH > areaH && areaW > 1 {
		g = layoutGrid(areaW-1, areaH, n, height, keep)
		g.scrollbar = true
	}
	return g
}

func columnTracks(w, n int) []rect {
	inner := max(1, w-2*gridMarginX)
	cols := max(1, min(n, (inner+gridGapX)/(minCardWidth+gridGapX)))
	usable := inner - gridGapX*(cols-1)
	tracks := make([]rect, cols)
	for col := range tracks {
		tracks[col] = rect{x: gridMarginX + col*(usable/cols) + min(col, usable%cols) + col*gridGapX, w: usable / cols}
		if col < usable%cols {
			tracks[col].w++
		}
	}
	return tracks
}

func layoutGrid(w, areaH, n int, height cardHeight, keep []int) gridSpec {
	tracks := columnTracks(w, n)
	g := gridSpec{cols: len(tracks), tracks: tracks, columns: make([]int, n), cells: make([]rect, n)}
	kept := len(keep) == n && slices.Max(keep) < g.cols
	bottoms := make([]int, g.cols)
	for col := range bottoms {
		bottoms[col] = gridMarginY
	}
	for i := range n {
		var col, h int
		if kept {
			col, h = keep[i], height(i, tracks[keep[i]].w)
		} else {
			col, h = placeCard(i, areaH, tracks, bottoms, height)
		}
		g.columns[i] = col
		g.cells[i] = rect{tracks[col].x, bottoms[col], tracks[col].w, h}
		bottoms[col] += h + gridGapY
	}
	g.contentH = slices.Max(bottoms) - gridGapY + gridMarginY
	return g
}

func placeCard(i, areaH int, tracks []rect, bottoms []int, height cardHeight) (col, h int) {
	for col, bottom := range bottoms {
		if h := height(i, tracks[col].w); bottom+h+gridMarginY <= areaH {
			return col, h
		}
	}
	col = slices.Index(bottoms, slices.Min(bottoms))
	return col, height(i, tracks[col].w)
}

func singleCellGrid(w, h int) gridSpec {
	cell := rect{gridMarginX, gridMarginY, max(1, w-2*gridMarginX), max(1, h-2*gridMarginY)}
	return gridSpec{cols: 1, contentH: h, tracks: []rect{{x: cell.x, w: cell.w}}, columns: []int{0}, cells: []rect{cell}}
}

func (g gridSpec) cell(i int) rect {
	if i < 0 || i >= len(g.cells) {
		return rect{}
	}
	return g.cells[i]
}

func clampScroll(offset, contentH, areaH int) int {
	return clamp(offset, 0, max(0, contentH-areaH))
}

func scrollToShow(offset int, cell rect, areaH int) int {
	top, bottom := cell.y-gridMarginY, cell.y+cell.h+gridMarginY
	if top < offset {
		return top
	}
	if bottom > offset+areaH {
		return bottom - areaH
	}
	return offset
}
