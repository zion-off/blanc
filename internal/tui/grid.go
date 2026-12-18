package tui

const (
	minCardWidth  = 46
	minCardHeight = 7
	cardChrome    = 2
	cardGutter    = 1
	gridGapX      = 1
	gridGapY      = 1
	inspectorWide = 36
	inspectorMin  = 76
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
	cols := max(1, min(n, (w+gridGapX)/(minCardWidth+gridGapX)))
	rows := (n + cols - 1) / cols
	cardH := max(minCardHeight, (h-gridGapY*(rows-1))/rows)
	g := gridSpec{cols: cols, rows: rows, cardH: cardH, contentH: rows*cardH + gridGapY*(rows-1), cells: make([]rect, 0, n)}
	usable := w - gridGapX*(cols-1)
	for i := range n {
		col, row := i%cols, i/cols
		x := col*(usable/cols) + min(col, usable%cols) + col*gridGapX
		cw := usable / cols
		if col < usable%cols {
			cw++
		}
		g.cells = append(g.cells, rect{x, row * (cardH + gridGapY), cw, cardH})
	}
	return g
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
	if cell.y < offset {
		return cell.y
	}
	if cell.y+cell.h > offset+areaH {
		return cell.y + cell.h - areaH
	}
	return offset
}
