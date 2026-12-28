package tui

// The inspector beside the cards is the same in both layouts. What differs is
// how much width the cards keep when it was made wider than its default.

// sidePaneWidth is the width of the pane within total columns: the width the
// maximized view uses, but a wider one than the default gives way so that rest
// columns are left for the cards. It is 0 when there is no room.
func (w *workspace) sidePaneWidth(total, rest int) int {
	width := w.split.widthFor(total)
	if width == 0 {
		return 0
	}
	return min(width, widestPane(total, rest))
}

func widestPane(total, rest int) int {
	return max(inspectorWide, total-rest-2*gridMarginX)
}

// sidePaneIn is where the pane goes: on the right of the area.
func (w *workspace) sidePaneIn(area rect, rest int) (rect, bool) {
	if w.inspectorHidden {
		return rect{}, false
	}
	width := w.sidePaneWidth(area.w-2*gridMarginX, rest)
	if width == 0 {
		return rect{}, false
	}
	return rect{area.w - gridMarginX - width, gridMarginY, width, max(minCardHeight, area.h-2*gridMarginY)}, true
}

func (w *workspace) resizeSidePane(x, rest int) {
	total := w.area.w - 2*gridMarginX
	w.split.moveDivider(total, max(x-gridMarginX, total-widestPane(total, rest)))
}

// cardArea is the part of the area the cards take.
func (w *workspace) cardArea(area rect) rect {
	if pane, ok := w.view().sidePane(area); ok {
		area.w = pane.x
	}
	return area
}

// toggleSidePane opens or closes the pane, and reports whether it could.
func (c *controller) toggleSidePane() bool {
	if !c.ws.view().paneFits() {
		return false
	}
	c.ws.inspectorHidden = !c.ws.inspectorHidden
	c.ws.revealFocus = true
	c.layout.rememberInspector(c.ws.inspectorHidden)
	c.log.Info("inspector toggled", "open", !c.ws.inspectorHidden)
	return true
}

// paneLines draws the inspector on its own, beside the cards.
func (v *cardView) paneLines() []string {
	v.inspectorW, v.standalone = v.rect.w, true
	out := v.blankRows(v.c.bodyTop())
	side := v.inspectorLines(max(0, v.rect.h-v.c.bodyTop()-cardPadY))
	for _, line := range side {
		out = append(out, v.divider()+line)
	}
	out = append(out, v.blankRows(cardPadY)...)
	v.emitDivider()
	for _, h := range v.late {
		v.emit(h.area, h.target)
	}
	return out
}
