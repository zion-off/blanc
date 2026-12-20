package domain

type PlacementKind int

const (
	PlacedBottom PlacementKind = iota
	PlacedTop
	PlacedBefore
	PlacedAfter
)

type Placement struct {
	Kind     PlacementKind
	AnchorID int64
}

func PlaceBottom() Placement { return Placement{Kind: PlacedBottom} }

func PlaceTop() Placement { return Placement{Kind: PlacedTop} }

func PlaceBefore(anchorID int64) Placement {
	return Placement{Kind: PlacedBefore, AnchorID: anchorID}
}

func PlaceAfter(anchorID int64) Placement {
	return Placement{Kind: PlacedAfter, AnchorID: anchorID}
}

var positions = []struct {
	kind PlacementKind
	name string
}{
	{PlacedTop, "top"},
	{PlacedBottom, "bottom"},
	{PlacedBefore, "before"},
	{PlacedAfter, "after"},
}

// Position is the name the store protocol gives the placement's position:
// top, bottom, before or after.
func (p Placement) Position() string {
	for _, pos := range positions {
		if pos.kind == p.Kind {
			return pos.name
		}
	}
	return ""
}

// ParsePlacement reads a placement of the store protocol. It rejects an
// unknown position; whether the anchor fits the position is checked where
// the items are placed.
func ParsePlacement(position string, anchorID int64) (Placement, error) {
	for _, pos := range positions {
		if pos.name == position {
			return Placement{Kind: pos.kind, AnchorID: anchorID}, nil
		}
	}
	return Placement{}, Invalid("placement position %q must be one of top, bottom, before, after", position)
}
