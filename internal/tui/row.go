package tui

const (
	rowUpdatedWidth = 6
	rowGap          = 2
)

type rowGeom struct {
	assignW          int
	updatedX         int
	updatedW         int
	statusX, statusW int
}

func planRow(width, assigneeLen, statusLen int, withUpdated bool) rowGeom {
	g := rowGeom{statusW: min(statusLen, max(0, width))}
	g.statusX = max(0, width) - g.statusW
	free := max(0, g.statusX-rowGap)
	g.assignW = min(assigneeLen, free)
	if g.assignW > 0 {
		free = max(0, free-g.assignW-rowGap)
	}
	if withUpdated && free >= rowUpdatedWidth {
		g.updatedW = rowUpdatedWidth
		g.updatedX = g.statusX - rowGap - g.updatedW
	}
	return g
}
