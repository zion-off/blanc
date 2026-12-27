package tui

type rect struct {
	x, y, w, h int
}

func (r rect) contains(x, y int) bool {
	return x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h
}

func (r rect) intersect(o rect) rect {
	x1, y1 := max(r.x, o.x), max(r.y, o.y)
	x2, y2 := min(r.x+r.w, o.x+o.w), min(r.y+r.h, o.y+o.h)
	if x2 <= x1 || y2 <= y1 {
		return rect{}
	}
	return rect{x1, y1, x2 - x1, y2 - y1}
}

func (r rect) empty() bool { return r.w <= 0 || r.h <= 0 }

func (r rect) shift(dx, dy int) rect { return rect{r.x + dx, r.y + dy, r.w, r.h} }

type hitKind int

const (
	hitNone hitKind = iota
	hitNewList
	hitArchived
	hitBoard
	hitBoardScroll
	hitInspectorToggle
	hitListsMenu
	hitStatusesMenu
	hitBack
	hitTab
	hitChipScroll
	hitCardHeader
	hitCardAssignee
	hitCardActions
	hitCardArchive
	hitCardMaximize
	hitCardHide
	hitCardBody
	hitCardTop
	hitRow
	hitRowStatus
	hitRowAssignee
	hitRowActions
	hitAdd
	hitFilterClear
	hitInspectorPane
	hitInspectorStatus
	hitInspectorTitle
	hitInspectorAssignee
	hitInspectorNotes
	hitInspectorMeta
	hitInspectorMetaRemove
	hitInspectorMetaAdd
	hitInspectorEditor
	hitInspectorSuggestion
	hitInspectorDivider
	hitPopoverOption
	hitScrollbar
	hitBlocker
)

type hitTarget struct {
	kind  hitKind
	card  cardID
	item  int64
	index int
}

type hitRegion struct {
	area   rect
	target hitTarget
}

type hitMap struct {
	regions []hitRegion
}

func (h *hitMap) reset() { h.regions = h.regions[:0] }

func (h *hitMap) add(area rect, target hitTarget) {
	if !area.empty() {
		h.regions = append(h.regions, hitRegion{area: area, target: target})
	}
}

func (h *hitMap) areaAt(x, y int) (rect, hitTarget) {
	for i := len(h.regions) - 1; i >= 0; i-- {
		if h.regions[i].area.contains(x, y) {
			return h.regions[i].area, h.regions[i].target
		}
	}
	return rect{}, hitTarget{}
}

func (h *hitMap) at(x, y int) hitTarget {
	for i := len(h.regions) - 1; i >= 0; i-- {
		if h.regions[i].area.contains(x, y) {
			return h.regions[i].target
		}
	}
	return hitTarget{}
}

func (h *hitMap) find(kind hitKind, card cardID, item int64) (rect, bool) {
	for i := len(h.regions) - 1; i >= 0; i-- {
		if t := h.regions[i].target; t.kind == kind && t.card == card && t.item == item {
			return h.regions[i].area, true
		}
	}
	return rect{}, false
}

type emitter func(area rect, target hitTarget)

func (h *hitMap) emitter(origin rect, clip rect) emitter {
	return func(area rect, target hitTarget) {
		h.add(area.shift(origin.x, origin.y).intersect(clip), target)
	}
}

func onRow(kind hitKind) bool {
	switch kind {
	case hitRow, hitRowStatus, hitRowAssignee, hitRowActions:
		return true
	}
	return false
}

func onHeader(kind hitKind) bool {
	switch kind {
	case hitCardHeader, hitCardAssignee, hitCardActions:
		return true
	}
	return false
}

func onLight(kind hitKind) bool {
	switch kind {
	case hitCardArchive, hitCardMaximize, hitCardHide:
		return true
	}
	return false
}

func inInspector(kind hitKind) bool {
	switch kind {
	case hitInspectorPane, hitInspectorStatus, hitInspectorTitle, hitInspectorAssignee, hitInspectorNotes,
		hitInspectorMeta, hitInspectorMetaRemove, hitInspectorMetaAdd, hitInspectorEditor, hitInspectorSuggestion:
		return true
	}
	return false
}
