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
	// dropStacked is set when the two cards share a column, so that the drop
	// is above or below the target rather than beside it.
	dropStacked bool
	lastY       int
	edge        int
	gridEdge    int
	ticking     bool
}

func (d dragState) idle() bool { return d.kind == dragNone }

func (d dragState) draggingItem() bool { return d.kind == dragItem && d.active }

func (d dragState) draggingCard() bool { return d.kind == dragCard && d.active }

func (d dragState) resizingInspector() bool { return d.kind == dragInspector && d.active }
