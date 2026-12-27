package tui

func (p *pointer) beginInspectorResize(t hitTarget) {
	*p.drag = dragState{kind: dragInspector, card: t.card, active: true}
	p.c.log.Debug("inspector resize started", "card_id", t.card, "width", p.inspectorWidthOf(t.card))
}

func (p *pointer) resizeInspector(x int) {
	p.ws.view().resizeInspector(p.drag.card, x-p.ws.area.x)
}

func (p *pointer) endInspectorResize(d dragState) {
	p.c.log.Debug("inspector resize finished", "card_id", d.card, "width", p.inspectorWidthOf(d.card))
	p.c.inspector.remember(p.ws.split.width)
}

func (p *pointer) inspectorWidthOf(card cardID) int { return p.ws.view().paneWidthOf(card) }
