package tui

func (p *pointer) beginInspectorResize(t hitTarget) {
	*p.drag = dragState{kind: dragInspector, list: t.list, active: true}
	p.c.log.Debug("inspector resize started", "list_id", t.list, "width", p.inspectorWidthOf(t.list))
}

func (p *pointer) resizeInspector(x int) {
	if p.ws.maxed != p.drag.list {
		return
	}
	cell, ok := p.ws.cellFor(p.drag.list)
	if !ok {
		return
	}
	p.ws.split.moveDivider(cell.w, x-p.ws.area.x-cell.x)
}

func (p *pointer) endInspectorResize(d dragState) {
	p.c.log.Debug("inspector resize finished", "list_id", d.list, "width", p.inspectorWidthOf(d.list))
	p.c.inspector.remember(p.ws.split.width)
}

func (p *pointer) inspectorWidthOf(list int64) int {
	cell, ok := p.ws.cellFor(list)
	if !ok {
		return 0
	}
	return p.ws.inspectorWidth(cell.w)
}
