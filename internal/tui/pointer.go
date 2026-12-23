package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/domain"
)

const (
	dragScrollInterval = 70 * time.Millisecond
	chipScrollStep     = 8
)

type pointer struct {
	c      *controller
	hits   *hitMap
	ws     *workspace
	ov     *overlays
	drag   *dragState
	hover  *hitTarget
	clicks *clickTracker
	lights *clickTracker
	roll   *wheelGesture
}

func (p *pointer) handle(kind mouseKind, x, y int) tea.Cmd {
	if p.ov.popover != nil {
		return p.popover(kind, x, y)
	}
	if p.ov.peek != nil && kind == mousePress {
		p.c.dismissPeek("click")
		return nil
	}
	if kind == mousePress && p.ov.editor.active() {
		return p.editorPress(x, y)
	}
	switch kind {
	case mouseMotion:
		*p.hover = p.hits.at(x, y)
		p.ov.editor.point(*p.hover)
	case mousePress:
		return p.press(x, y)
	case mouseDrag:
		return p.dragMove(x, y)
	case mouseRelease:
		return p.release(x, y)
	case mouseWheelUp:
		return p.wheel(x, y, -1)
	case mouseWheelDown:
		return p.wheel(x, y, 1)
	}
	return nil
}

func (p *pointer) lightAction(kind hitKind) actionKind {
	switch {
	case kind == hitCardArchive:
		return actArchiveList
	case kind == hitCardMaximize:
		return actMaximize
	case p.ws.maxed != 0:
		return actBack
	}
	return actHideCard
}

func (p *pointer) popover(kind mouseKind, x, y int) tea.Cmd {
	pop := p.ov.popover
	t := p.hits.at(x, y)
	switch kind {
	case mouseMotion, mouseDrag:
		pop.hover = noHover
		if t.kind == hitPopoverOption {
			pop.hover = t.index
		}
	case mousePress:
		switch {
		case t.kind == hitPopoverOption:
			p.ov.popover = nil
			return p.c.pickStatus(pop, t.index)
		case t.kind == hitBlocker && t.index == 1:
			p.ov.popover = nil
		}
	case mouseWheelUp:
		pop.cursor = max(0, pop.cursor-1)
	case mouseWheelDown:
		pop.cursor = min(pop.optionCount()-1, pop.cursor+1)
	}
	return nil
}

func (p *pointer) press(x, y int) tea.Cmd {
	area, t := p.hits.areaAt(x, y)
	clicks := p.clicks.register(x, y)
	if p.ov.field.active && t.kind != hitNewList && p.ov.field.value() == "" {
		p.ov.field.close()
	}
	do := func(kind actionKind) tea.Cmd {
		return p.c.perform(action{Kind: kind, CardID: t.card, TargetID: t.item})
	}
	switch t.kind {
	case hitChip:
		return do(actToggleChip)
	case hitTab:
		return do(actTab)
	case hitBack:
		return do(actBack)
	case hitNewList:
		if p.ov.field.active {
			return nil
		}
		return do(actNewList)
	case hitShowAll:
		return do(actShowAll)
	case hitHideAll:
		return do(actHideAll)
	case hitChipScroll:
		p.ws.chipOff = max(0, p.ws.chipOff+t.index*chipScrollStep)
	case hitArchived:
		return do(actShowArchived)
	case hitFeed:
		return do(actFeed)
	case hitCardArchive, hitCardMaximize, hitCardHide:
		p.clicks.reset()
		if p.lights.register(x, y) >= 2 {
			return nil
		}
		return do(p.lightAction(t.kind))
	case hitCardAssignee:
		return tea.Batch(do(actFocusCard), do(actAssignList))
	case hitCardHeader:
		cmd := do(actFocusCard)
		*p.drag = dragState{kind: dragCard, card: t.card}
		if clicks >= 2 {
			*p.drag = dragState{}
			return tea.Batch(cmd, do(actMaximize))
		}
		return cmd
	case hitRow:
		cmd := tea.Batch(do(actFocusCard), do(actSelectItem))
		if !p.ws.feedOpen() {
			*p.drag = dragState{kind: dragItem, card: t.card, item: t.item, overCard: t.card, overIndex: t.index}
		}
		if clicks >= 2 {
			*p.drag = dragState{}
			return tea.Batch(cmd, do(actEditTitle))
		}
		return cmd
	case hitRowStatus:
		return tea.Batch(do(actSelectItem), do(actStatus))
	case hitRowAssignee:
		return tea.Batch(do(actSelectItem), do(actAssign))
	case hitRowActions:
		return tea.Batch(do(actSelectItem), do(actItemActions))
	case hitCardActions:
		return tea.Batch(do(actFocusCard), do(actListActions))
	case hitInspectorStatus:
		return p.c.openInspectorStatus(t, area)
	case hitInspectorTitle, hitInspectorAssignee, hitInspectorNotes:
		return p.c.editFromClick(t)
	case hitInspectorMeta, hitInspectorMetaRemove, hitInspectorMetaAdd:
		return p.c.clickMeta(t)
	case hitInspectorDivider:
		p.beginInspectorResize(t)
	case hitAdd:
		return do(actAddEnd)
	case hitFilterClear:
		if cd, ok := p.ws.cardAt(t.card); ok {
			p.c.dropFilter(cd)
		}
	case hitCardBody, hitCardTop:
		return do(actFocusCard)
	case hitScrollbar:
		p.scrollTo(y)
	}
	return nil
}

func (p *pointer) scrollTo(y int) {
	g, a := p.ws.grid, p.ws.area
	if a.h <= 1 || g.contentH <= a.h {
		return
	}
	p.ws.scrollY = clampScroll((y-a.y)*(g.contentH-a.h)/(a.h-1), g.contentH, a.h)
}

func (p *pointer) wheel(x, y, dir int) tea.Cmd {
	t := p.hits.at(x, y)
	if t.kind == hitInspectorSuggestion {
		if menu := p.ov.editor.menu(); menu != nil && menu.scroll(dir) {
			return nil
		}
	}
	if t.kind == hitInspectorEditor && p.ov.editor.wheel(dir) {
		return nil
	}
	if inInspector(t.kind) {
		if cd, ok := p.ws.cardAt(t.card); ok {
			cd.inspector.by(dir * wheelStep)
		}
		return nil
	}
	switch t.kind {
	case hitChip, hitTab, hitChipScroll, hitNewList, hitArchived, hitFeed, hitShowAll, hitHideAll, hitBack:
		p.ws.chipOff = max(0, p.ws.chipOff+dir*chipScrollStep)
		return nil
	}
	if !p.roll.scrollsGrid() && p.wheelCard(t, dir) {
		return nil
	}
	p.roll.take(noCard)
	p.ws.scrollY = clampScroll(p.ws.scrollY+dir*wheelStep, p.ws.grid.contentH, p.ws.area.h)
	return nil
}

// wheelCard scrolls the card under the pointer. It reports whether the card
// keeps the wheel: it moved, or it reached its end during this run.
func (p *pointer) wheelCard(t hitTarget, dir int) bool {
	if !(onRow(t.kind) || onHeader(t.kind) || t.kind == hitCardBody || t.kind == hitCardTop || t.kind == hitAdd) {
		return false
	}
	cd, ok := p.ws.cardAt(t.card)
	if !ok {
		return false
	}
	before := cd.vp.offset
	cd.scroll(dir*cardWheelStep, p.lift().shownItems(cd))
	if cd.vp.offset == before {
		if !p.roll.scrollsCard(cd.id) {
			return false
		}
		p.c.log.Debug("wheel held at the end of a card", "card_id", cd.id, "direction", dir)
	}
	p.roll.take(cd.id)
	return true
}

func (p *pointer) dragMove(x, y int) tea.Cmd {
	*p.hover = hitTarget{}
	t := p.hits.at(x, y)
	d := p.drag
	switch d.kind {
	case dragItem:
		p.dragItemTo(t, x, y)
		return p.startDragScroll()
	case dragCard:
		p.dragCardTo(t, x, y)
	case dragInspector:
		p.resizeInspector(x)
	}
	return nil
}

func (p *pointer) lift() lift { return p.ws.liftOf(*p.drag) }

func (p *pointer) dragItemTo(t hitTarget, x, y int) {
	d := p.drag
	from := p.lift().from
	wasLifted := d.active
	d.gridEdge = 0
	switch a := p.ws.area; {
	case y <= a.y:
		d.gridEdge = -1
	case y >= a.y+a.h-1:
		d.gridEdge = 1
	}
	d.edge = 0
	switch {
	case onRow(t.kind):
		if !p.slotHolds(t, y) {
			d.overCard, d.overIndex = t.card, t.index
		}
	case onHeader(t.kind), onLight(t.kind), t.kind == hitCardTop:
		d.overCard, d.overIndex = t.card, 0
	case t.kind == hitCardBody, t.kind == hitAdd, t.kind == hitFilterClear, t.kind == hitChip, t.kind == hitTab:
		d.overCard, d.overIndex = t.card, endOfCard
	default:
		d.overCard, d.overIndex = d.card, from
		d.active = true
	}
	if cd, ok := p.ws.cards[d.overCard.list()]; ok {
		d.overIndex = min(d.overIndex, len(p.lift().others(cd)))
	}
	if d.overCard != d.card || d.overIndex != from {
		d.active = true
	}
	if d.active && !wasLifted {
		p.c.log.Debug("item lifted", "card_id", d.card, "item_id", d.item)
	}
	if d.overCard == d.card {
		d.edge = p.rowEdge(t, y)
	}
	l := p.lift()
	p.fitViews(l, l.shownItems)
}

// slotHolds reports whether moving the lifted item to the row under the
// pointer would take it out from under the pointer, which happens when that
// row is taller than it and would make the two swap back and forth.
func (p *pointer) slotHolds(t hitTarget, y int) bool {
	d := p.drag
	cd, ok := p.ws.cards[t.card.list()]
	l := p.lift()
	if !ok || !l.active() || d.overCard != t.card || t.index == d.overIndex {
		return false
	}
	area, found := p.hits.find(hitRow, t.card, t.item)
	if !found {
		return false
	}
	height := cd.metrics().height(l.held)
	if t.index > d.overIndex {
		return y < area.y+area.h-height
	}
	return y >= area.y+height
}

func (p *pointer) rowEdge(t hitTarget, y int) int {
	cd, ok := p.ws.cards[t.card.list()]
	if !ok {
		return 0
	}
	switch {
	case onHeader(t.kind), onLight(t.kind), t.kind == hitCardTop:
		return -1
	case t.kind == hitAdd:
		return 1
	case onRow(t.kind):
		area, found := p.hits.find(hitRow, t.card, t.item)
		stack := cd.metrics().stack(p.lift().shownItems(cd))
		if !found || t.index >= stack.count() {
			return 0
		}
		line := max(0, stack.top(t.index)-cd.vp.offset) + y - area.y
		switch {
		case line < edgeReach:
			return -1
		case line >= cd.bodyRows-edgeReach:
			return 1
		}
	}
	return 0
}

const edgeReach = 2

func (p *pointer) dragCardTo(t hitTarget, x, y int) {
	d := p.drag
	if t.card == 0 || t.card == d.card || !p.ws.isShown(t.card.list()) {
		return
	}
	cell, ok := p.ws.cellFor(t.card)
	if !ok {
		return
	}
	d.dropCard = t.card
	from, ok := p.ws.cellFor(d.card)
	d.dropStacked = ok && from.x == cell.x
	if d.dropStacked {
		d.dropAfter = y-p.ws.area.y+p.ws.scrollY >= cell.y+cell.h/2
	} else {
		d.dropAfter = x >= p.ws.area.x+cell.x+cell.w/2
	}
	d.active = true
}

func (p *pointer) release(x, y int) tea.Cmd {
	d := *p.drag
	*p.drag = dragState{}
	if !d.active {
		return nil
	}
	switch d.kind {
	case dragCard:
		if d.dropCard != 0 && p.ws.reorder(d.card.list(), d.dropCard.list(), d.dropAfter) {
			p.ws.revealFocus = true
			return p.c.notify("Moved “"+p.ws.listName(d.card.list())+"”", false)
		}
	case dragItem:
		l := p.ws.liftOf(d)
		cmd := p.dropItem(l)
		p.fitViews(l, func(cd *card) []domain.Item { return cd.rows })
		p.c.log.Debug("item drag released", "card_id", d.card, "item_id", d.item, "over_card_id", d.overCard, "slot", d.overIndex, "moved", cmd != nil)
		return cmd
	case dragInspector:
		p.endInspectorResize(d)
	}
	return nil
}

func (p *pointer) fitViews(l lift, shown func(*card) []domain.Item) {
	for _, id := range []cardID{l.drag.card, l.drag.overCard} {
		if cd, ok := p.ws.cards[id.list()]; ok {
			cd.clampView(shown(cd))
		}
	}
}

func (p *pointer) dropItem(l lift) tea.Cmd {
	d := l.drag
	if l.from < 0 {
		p.c.log.Debug("item drop skipped, the item is gone", "card_id", d.card, "item_id", d.item)
		return nil
	}
	var rest []domain.Item
	if dest, ok := p.ws.cards[d.overCard.list()]; ok {
		rest = l.others(dest)
	}
	if d.overCard == d.card {
		if d.overIndex == l.from {
			return nil
		}
		return p.c.perform(action{Kind: actMoveTo, CardID: d.card, TargetID: d.item, Placement: placeAmong(rest, d.overIndex)})
	}
	at := domain.PlaceBottom()
	if d.overIndex < len(rest) {
		at = domain.PlaceBefore(rest[d.overIndex].ID)
	}
	return p.c.perform(action{Kind: actMoveToList, CardID: d.card, TargetID: d.item, DestID: d.overCard.list(), Placement: at})
}

func placeAmong(rest []domain.Item, index int) domain.Placement {
	switch {
	case index < len(rest):
		return domain.PlaceBefore(rest[index].ID)
	case len(rest) > 0:
		return domain.PlaceAfter(rest[len(rest)-1].ID)
	}
	return domain.PlaceBottom()
}

func (p *pointer) startDragScroll() tea.Cmd {
	d := p.drag
	if d.ticking || !p.canScroll() {
		return nil
	}
	d.ticking = true
	return tea.Tick(dragScrollInterval, func(time.Time) tea.Msg { return dragScrollMsg{} })
}

func (p *pointer) canScroll() bool {
	d := p.drag
	if !d.active || d.kind != dragItem {
		return false
	}
	if cd, ok := p.ws.cards[d.card.list()]; ok && d.edge != 0 {
		if d.edge < 0 && cd.vp.offset > 0 || d.edge > 0 && cd.hiddenBelow(p.lift().shownItems(cd)) > 0 {
			return true
		}
	}
	a, g := p.ws.area, p.ws.grid
	return d.gridEdge < 0 && p.ws.scrollY > 0 || d.gridEdge > 0 && p.ws.scrollY < g.contentH-a.h
}

func (p *pointer) onDragScroll() tea.Cmd {
	d := p.drag
	d.ticking = false
	if !p.canScroll() {
		return nil
	}
	if cd, ok := p.ws.cards[d.card.list()]; ok && d.edge != 0 {
		l := p.lift()
		shown := l.shownItems(cd)
		cd.scroll(d.edge, shown)
		if d.overCard == d.card {
			line := cd.vp.offset
			if d.edge > 0 {
				line += cd.bodyRows - 1
			}
			d.overIndex = min(cd.metrics().stack(shown).at(line), len(l.others(cd)))
		}
	} else if d.gridEdge != 0 {
		p.ws.scrollY = clampScroll(p.ws.scrollY+d.gridEdge, p.ws.grid.contentH, p.ws.area.h)
	}
	offset := 0
	if cd, ok := p.ws.cards[d.card.list()]; ok {
		offset = cd.vp.offset
	}
	p.c.log.Debug("drag auto-scroll", "edge", d.edge, "grid_edge", d.gridEdge, "over_index", d.overIndex, "offset", offset)
	return p.startDragScroll()
}
