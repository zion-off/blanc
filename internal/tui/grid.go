package tui

const (
	minCardWidth  = 46
	minCardHeight = 10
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

type gridSpec struct {
	cols, rows int
	cardH      int
	contentH   int
	cells      []rect
	scrollbar  bool
}

func computeGrid(areaW, areaH, n int) gridSpec {
	if n == 0 || areaW <= 0 || areaH <= 0 {
		return gridSpec{}
	}
	g := layoutGrid(areaW, areaH, n)
	if g.contentH > areaH && areaW > 1 {
		g = layoutGrid(areaW-1, areaH, n)
		g.scrollbar = true
	}
	return g
}

func layoutGrid(w, h, n int) gridSpec {
	return fillGrid(w, h, n, fitColumns(w, n, minCardWidth))
}

// fitColumns is how many of n cards at least minW wide fit beside each other.
func fitColumns(w, n, minW int) int {
	inner := max(1, w-2*gridMarginX)
	return max(1, min(n, (inner+gridGapX)/(minW+gridGapX)))
}

func columnSpan(w, n int) int { return fitColumns(w, n, minColumnWidth) }

// columnGrid lays the columns of the board out in one row.
func columnGrid(w, h, n int) gridSpec {
	if n == 0 || w <= 0 || h <= 0 {
		return gridSpec{}
	}
	g := fillGrid(w, h, n, n)
	g.contentH = max(h, g.contentH)
	return g
}

func fillGrid(w, h, n, cols int) gridSpec {
	inner := max(1, w-2*gridMarginX)
	rows := (n + cols - 1) / cols
	cardH := max(minCardHeight, (h-2*gridMarginY-gridGapY*(rows-1))/rows)
	g := gridSpec{cols: cols, rows: rows, cardH: cardH, contentH: 2*gridMarginY + rows*cardH + gridGapY*(rows-1), cells: make([]rect, 0, n)}
	usable := inner - gridGapX*(cols-1)
	for i := range n {
		col, row := i%cols, i/cols
		x := gridMarginX + col*(usable/cols) + min(col, usable%cols) + col*gridGapX
		cw := usable / cols
		if col < usable%cols {
			cw++
		}
		g.cells = append(g.cells, rect{x, gridMarginY + row*(cardH+gridGapY), cw, cardH})
	}
	return g
}

func singleCellGrid(w, h int) gridSpec {
	cell := rect{gridMarginX, gridMarginY, max(1, w-2*gridMarginX), max(1, h-2*gridMarginY)}
	return gridSpec{cols: 1, rows: 1, cardH: cell.h, contentH: h, cells: []rect{cell}}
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
