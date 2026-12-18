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
