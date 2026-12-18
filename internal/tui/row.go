package tui

const (
	rowPencilWidth  = 3
	rowUpdatedWidth = 6
	rowGap          = 2
	rowMinTitle     = 10
	rowShrunkTitle  = 3
	statusDropBelow = 30
)

type rowGeom struct {
	titleW, assignX, assignW int
	pencilX                  int
	updatedX                 int
	statusX, statusW         int
}

func planRow(cw, cardW, titleLen, assigneeLen, statusW int, withUpdated bool) rowGeom {
	g := rowGeom{statusW: statusW}
	if cardW < statusDropBelow {
		g.statusW = 0
	}
	g.statusX = cw - g.statusW
	right := g.statusX
	if withUpdated {
		g.updatedX = right - rowUpdatedWidth
		right = g.updatedX
	}
	g.pencilX = right - rowPencilWidth
	avail := max(0, g.pencilX-1)

	title, assignee := titleLen, assigneeLen
	if assignee > 0 {
		assignee += rowGap
	}
	excess := title + assignee - avail
	if excess > 0 {
		shrink := min(excess, max(0, title-min(title, rowMinTitle)))
		title -= shrink
		excess -= shrink
	}
	if excess > 0 && assignee > 0 {
		shrink := min(excess, max(0, assignee-(rowGap+2)))
		assignee -= shrink
		excess -= shrink
	}
	if excess > 0 && assignee > 0 && excess >= assignee {
		excess -= assignee
		assignee = 0
	}
	if excess > 0 {
		title = max(min(title, rowShrunkTitle), title-excess)
	}
	g.titleW = title
	if assignee > 0 {
		g.assignX = title + rowGap
		g.assignW = assignee - rowGap
	}
	return g
}
