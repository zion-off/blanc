package tui

const (
	overlayMinWidth = 30
	overlayPadX     = 2
	overlayPadY     = 1
)

type anchoredBox struct {
	listID int64
	itemID int64
	on     hitKind
	anchor rect
	box    rect
}

func (a *anchoredBox) follow(hits *hitMap) bool {
	anchor, ok := hits.find(a.on, a.listID, a.itemID)
	if ok {
		a.anchor = anchor
	}
	return ok
}

func (a *anchoredBox) placeNear(width, height, screenW, screenH int, alignRight bool) {
	x := a.anchor.x
	if alignRight {
		x = a.anchor.x + a.anchor.w - width
	}
	x = clamp(x, 0, max(0, screenW-width))
	y := a.anchor.y + a.anchor.h
	if y+height > screenH-1 {
		y = a.anchor.y - height
	}
	y = clamp(y, 0, max(0, screenH-height))
	a.box = rect{x, y, width, min(height, screenH)}
}
