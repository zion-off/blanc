package tui

func (p *pointer) beginInspectorResize(t hitTarget) {
	*p.drag = dragState{kind: dragInspector, card: t.card, active: true}
	p.c.log.Debug("inspector resize started", "card_id", t.card, "width", p.inspectorWidthOf(t.card))
}

func (p *pointer) resizeInspector(x int) {
	if p.ws.maxed != p.drag.card {
		return
	}
	cell, ok := p.ws.cellFor(p.drag.card)
	if !ok {
		return
	}
	p.ws.split.moveDivider(cell.w, x-p.ws.area.x-cell.x)
}

func (p *pointer) endInspectorResize(d dragState) {
	p.c.log.Debug("inspector resize finished", "card_id", d.card, "width", p.inspectorWidthOf(d.card))
	p.c.inspector.remember(p.ws.split.width)
}

func (p *pointer) inspectorWidthOf(card cardID) int {
	cell, ok := p.ws.cellFor(card)
	if !ok {
		return 0
	}
	return p.ws.inspectorWidth(cell.w)
}
