package tui

import "slices"

// viewLayout is how the workspace arranges cards. The grid shows lists and
// the board shows statuses; what differs between them is behind this.
type viewLayout interface {
	visibleCards() []*card
	cardAt(id cardID) (*card, bool)
	setFocus(id cardID)
	focusStep(delta int) bool
	focusNumber(n int) bool
	fixFocus()

	// settle brings the cards in line with the records before a frame;
	// editing is the item being edited, or 0.
	settle(editing int64)
	arrange(area rect, reveal bool) gridSpec
	scrollsToFocus() bool
	inspectorWidth(cardW int) int
	inspectorShown(id cardID) bool
	// paneWidthOf is the width of the inspector shown for a card, or 0.
	paneWidthOf(id cardID) int
	resizeInspector(id cardID, x int)
	sidePane(area rect) (rect, bool)
	// paneFits reports whether there is room for that pane.
	paneFits() bool
	emptyHint(keys *keymap) string
	// dialogHost is the card a dialog is centered on; without one it is
	// centered on the terminal.
	dialogHost() (rect, bool)
}

// view is the layout on screen. It is the one place that picks between them.
func (w *workspace) view() viewLayout {
	if w.board != nil {
		return w.board
	}
	return gridView{w}
}

func (w *workspace) cardAt(id cardID) (*card, bool) { return w.view().cardAt(id) }

func (w *workspace) visibleCards() []*card { return w.view().visibleCards() }

func (w *workspace) setFocus(id cardID) { w.view().setFocus(id) }

func (w *workspace) focusStep(delta int) bool { return w.view().focusStep(delta) }

func (w *workspace) focusNumber(n int) bool { return w.view().focusNumber(n) }

func (w *workspace) fixFocus() { w.view().fixFocus() }

func (w *workspace) inspectorShown(id cardID) bool { return w.view().inspectorShown(id) }

// gridView is the cards of the shown lists, one of them maximized or not.
type gridView struct{ w *workspace }

func (g gridView) cardAt(id cardID) (*card, bool) {
	cd, ok := g.w.cards[id.list()]
	return cd, ok
}

func (g gridView) visibleCards() []*card {
	ids := g.w.shown
	if g.w.maxed != noCard {
		ids = []int64{g.w.maxed.list()}
	}
	out := make([]*card, 0, len(ids))
	for _, id := range ids {
		if c, ok := g.w.cards[id]; ok {
			out = append(out, c)
		}
	}
	return out
}

func (g gridView) setFocus(id cardID) {
	if !g.w.isShown(id.list()) {
		return
	}
	g.w.focus = id
	if g.w.maxed != noCard {
		g.w.maxed = id
	}
}

func (g gridView) focusStep(delta int) bool {
	shown := g.w.shown
	i := slices.Index(shown, g.w.focus.list())
	if i < 0 {
		return false
	}
	j := clamp(i+delta, 0, len(shown)-1)
	if j == i {
		return false
	}
	g.setFocus(cardOf(shown[j]))
	return true
}

func (g gridView) focusNumber(n int) bool {
	if n < 1 || n > len(g.w.shown) || cardOf(g.w.shown[n-1]) == g.w.focus {
		return false
	}
	g.setFocus(cardOf(g.w.shown[n-1]))
	return true
}

func (g gridView) fixFocus() {
	w := g.w
	if !w.isShown(w.focus.list()) {
		w.focus = noCard
		if len(w.shown) > 0 {
			w.focus = cardOf(w.shown[0])
		}
	}
	if w.maxed != noCard && !w.isShown(w.maxed.list()) {
		w.maxed = noCard
	}
}

func (g gridView) arrange(area rect, _ bool) gridSpec {
	if g.w.maxed != noCard {
		return singleCellGrid(area.w, area.h)
	}
	return computeGrid(g.w.cardArea(area).w, area.h, len(g.visibleCards()))
}

func (g gridView) scrollsToFocus() bool { return g.w.maxed == noCard }

func (g gridView) inspectorWidth(cardW int) int {
	if g.w.maxed == noCard {
		return 0
	}
	return g.w.split.widthFor(cardW)
}

// inspectorShown is inside the maximized card, and otherwise beside the cards
// for the focused one.
func (g gridView) inspectorShown(id cardID) bool {
	if g.w.maxed == noCard {
		_, ok := g.sidePane(g.w.area)
		return ok && id == g.w.focus
	}
	cell, ok := g.w.cellFor(id)
	return ok && g.w.maxed == id && g.inspectorWidth(cell.w) > 0
}

func (g gridView) settle(int64) {}

func (g gridView) paneWidthOf(id cardID) int {
	if !g.inspectorShown(id) {
		return 0
	}
	if pane, ok := g.sidePane(g.w.area); ok {
		return pane.w
	}
	cell, _ := g.w.cellFor(id)
	return g.inspectorWidth(cell.w)
}

func (g gridView) resizeInspector(id cardID, x int) {
	switch cell, ok := g.w.cellFor(id); {
	case !g.inspectorShown(id):
	case g.w.maxed == noCard:
		g.w.resizeSidePane(x, minCardWidth+1)
	case ok:
		g.w.split.moveDivider(cell.w, x-cell.x)
	}
}

// paneFits is whether a card of full width, and a scrollbar, still fit beside
// the pane.
func (g gridView) paneFits() bool {
	total := g.w.area.w - 2*gridMarginX
	return total-inspectorWide-gridGapX-1 >= minCardWidth
}

func (g gridView) sidePane(area rect) (rect, bool) {
	if g.w.maxed != noCard || len(g.w.shown) == 0 || area.w-2*gridMarginX-inspectorWide-gridGapX-1 < minCardWidth {
		return rect{}, false
	}
	return g.w.sidePaneIn(area, minCardWidth+1)
}

func (g gridView) dialogHost() (rect, bool) { return g.w.cellFor(g.w.focus) }

func (g gridView) emptyHint(keys *keymap) string {
	if len(g.w.lists) == 0 {
		return "No lists yet. Press " + keys.label(actNewList) + " to create a list."
	}
	return "No lists shown. Press " + keys.label(actChooseLists) + " to choose lists, or " + keys.label(actNewList) + " to create one."
}

// wants reports whether the view needs the rows of a list. Both layouts show
// the same lists.
func (w *workspace) wants(id int64) bool { return w.isShown(id) }

func (w *workspace) wanted() []int64 { return slices.Clone(w.shown) }

// inspectorWidth is the width of the inspector inside a card cardW wide.
func (w *workspace) inspectorWidth(cardW int) int { return w.view().inspectorWidth(cardW) }
