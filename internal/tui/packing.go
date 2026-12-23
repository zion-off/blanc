package tui

import "slices"

type cardSlot struct {
	id     cardID
	loaded bool
}

// packing remembers where the cards were placed, so that they stay in their
// columns while their heights change.
type packing struct {
	areaW   int
	areaH   int
	slots   []cardSlot
	columns []int
	heights []int
}

type packRequest struct {
	areaW, areaH int
	slots        []cardSlot
	height       cardHeight
	// held keeps every card where and as tall as it was, apart from the card
	// under the dragged item, which may grow to make room for it.
	held bool
	over cardID
}

// arrange lays the cards out. They are packed again when the cards, their
// order, the size of the area or the number of columns change, or when keeping them in place costs
// at least a short card of scrolling. It reports whether a card changed
// column.
func (p *packing) arrange(r packRequest) (gridSpec, bool) {
	n := len(r.slots)
	same := p.areaW == r.areaW && p.areaH == r.areaH && slices.Equal(p.slots, r.slots)
	if same && r.held {
		return computeGrid(r.areaW, r.areaH, n, p.holding(r), p.columns), false
	}
	var keep []int
	if same {
		keep = p.columns
	}
	g := computeGrid(r.areaW, r.areaH, n, r.height, keep)
	if same && g.contentH > r.areaH {
		if packed := computeGrid(r.areaW, r.areaH, n, r.height, nil); g.contentH-max(packed.contentH, r.areaH) >= minCardHeight {
			g = packed
		}
	}
	moved := !slices.Equal(p.columns, g.columns)
	p.areaW, p.areaH, p.slots, p.columns = r.areaW, r.areaH, r.slots, g.columns
	p.heights = make([]int, len(g.cells))
	for i, cell := range g.cells {
		p.heights[i] = cell.h
	}
	return g, moved
}

func (p *packing) holding(r packRequest) cardHeight {
	return func(i, w int) int {
		if r.slots[i].id == r.over {
			return max(p.heights[i], r.height(i, w))
		}
		return p.heights[i]
	}
}
