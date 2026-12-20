package tui

const (
	itemFormFieldRows    = 1 + 2*inputFieldPadRows
	itemFormFirstFieldAt = 2
	itemFormHintToButton = 2
)

type itemFormZone int

const (
	zoneNone itemFormZone = iota
	zoneTitle
	zoneAssignee
	zoneMenu
	zoneStatus
	zoneNotes
	zoneButtons
)

type itemFormLayout struct {
	titleTop    int
	assigneeTop int
	menuTop     int
	menuRows    int
	statusTop   int
	status      int
	notesTop    int
	notesFirst  int
	notesRows   int
	buttons     int
}

func layoutItemForm(menuRows, notesRows int) itemFormLayout {
	y := itemFormFirstFieldAt
	next := func(rows int) int {
		top := y
		y += rows
		return top
	}
	var l itemFormLayout
	l.titleTop = next(itemFormFieldRows)
	l.assigneeTop = next(itemFormFieldRows)
	l.menuTop, l.menuRows = next(menuRows), menuRows
	l.statusTop = next(itemFormFieldRows)
	l.status = l.statusTop + inputFieldPadRows
	l.notesTop = next(notesRows + 2*inputFieldPadRows)
	l.notesFirst, l.notesRows = l.notesTop+inputFieldPadRows, notesRows
	l.buttons = y + itemFormHintToButton
	return l
}

func itemFormRowsFor(menuRows, notesRows int) int {
	return layoutItemForm(menuRows, notesRows).buttons + 1
}

func (l itemFormLayout) zoneAt(y int) itemFormZone {
	switch {
	case y == l.buttons:
		return zoneButtons
	case inRows(y, l.titleTop, itemFormFieldRows):
		return zoneTitle
	case inRows(y, l.assigneeTop, itemFormFieldRows):
		return zoneAssignee
	case inRows(y, l.menuTop, l.menuRows):
		return zoneMenu
	case inRows(y, l.statusTop, itemFormFieldRows):
		return zoneStatus
	case inRows(y, l.notesTop, l.notesRows+2*inputFieldPadRows):
		return zoneNotes
	}
	return zoneNone
}

func (l itemFormLayout) onNotesText(y int) bool { return inRows(y, l.notesFirst, l.notesRows) }

func inRows(y, top, count int) bool { return y >= top && y < top+count }
