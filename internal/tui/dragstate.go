package tui

type dragKind int

const (
	dragNone dragKind = iota
	dragItem
	dragCard
	dragInspector
)

type dragState struct {
	kind   dragKind
	card   cardID
	item   int64
	active bool
	// overCard and overIndex are the slot the lifted item sits in: the card
	// and the position among that card's other rows.
	overCard  cardID
	overIndex int
	dropCard  cardID
	dropAfter bool
	lastY     int
	edge      int
	gridEdge  int
	// side is the side of the board the pointer is at.
	side    int
	ticking bool
}

func (d dragState) idle() bool { return d.kind == dragNone }

func (d dragState) draggingItem() bool { return d.kind == dragItem && d.active }

func (d dragState) draggingCard() bool { return d.kind == dragCard && d.active }

func (d dragState) resizingInspector() bool { return d.kind == dragInspector && d.active }
