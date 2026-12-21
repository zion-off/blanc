package domain

import (
	"errors"
	"fmt"

	"github.com/zion-off/blanc/internal/rank"
)

type PlacementKind int

const (
	PlacedBottom PlacementKind = iota
	PlacedTop
	PlacedBefore
	PlacedAfter
	// placedUnknown is a position the store protocol does not name; the
	// placement keeps the name that was sent.
	placedUnknown PlacementKind = -1
)

type Placement struct {
	Kind     PlacementKind
	AnchorID int64
	// unknown is the name of a placedUnknown position, kept so the error
	// that rejects it names what was sent.
	unknown string
}

func PlaceBottom() Placement { return Placement{Kind: PlacedBottom} }

func PlaceTop() Placement { return Placement{Kind: PlacedTop} }

func PlaceBefore(anchorID int64) Placement {
	return Placement{Kind: PlacedBefore, AnchorID: anchorID}
}

func PlaceAfter(anchorID int64) Placement {
	return Placement{Kind: PlacedAfter, AnchorID: anchorID}
}

// positions pairs each kind with its rank position, which is also its name
// in the store protocol.
var positions = []struct {
	kind     PlacementKind
	position rank.Position
}{
	{PlacedTop, rank.Top},
	{PlacedBottom, rank.Bottom},
	{PlacedBefore, rank.Before},
	{PlacedAfter, rank.After},
}

// Rank is the placement as the rank package takes it. An unknown position
// keeps the name that was sent (an unknown kind has an empty one), which
// rank rejects.
func (p Placement) Rank() rank.Placement {
	at := rank.Placement{Position: rank.Position(p.unknown), AnchorID: p.AnchorID}
	for _, pos := range positions {
		if pos.kind == p.Kind {
			at.Position = pos.position
		}
	}
	return at
}

// Position is the name of the placement's position: top, bottom, before or
// after.
func (p Placement) Position() string { return string(p.Rank().Position) }

// ParsePlacement reads a placement by the name of its position. An unknown
// position gives a placement that fits no list and keeps the name; it is
// rejected, like an anchor that does not fit the position, with the rest
// of the request.
func ParsePlacement(position string, anchorID int64) Placement {
	for _, pos := range positions {
		if string(pos.position) == position {
			return Placement{Kind: pos.kind, AnchorID: anchorID}
		}
	}
	return Placement{Kind: placedUnknown, AnchorID: anchorID, unknown: position}
}

// Plan works out the ranks of n items placed at p in the list listID, whose
// other items are siblings in (rank, id) order. It is rank.Place with its
// errors given their kinds: invalid for a placement that does not fit the
// list, and no kind (an internal failure) for stored ranks that are not
// valid keys or are out of order.
func (p Placement) Plan(listID int64, siblings []rank.Ranked, n int) (rank.Plan, error) {
	at := p.Rank()
	plan, err := rank.Place(siblings, at, n)
	if err != nil {
		return rank.Plan{}, placementError(at, listID, err)
	}
	return plan, nil
}

// validate reports a placement that fits no list.
func (p Placement) validate() error {
	at := p.Rank()
	if err := at.Check(); err != nil {
		return placementError(at, 0, err)
	}
	return nil
}

func placementError(at rank.Placement, listID int64, err error) error {
	switch {
	case errors.Is(err, rank.ErrAnchor) && at.AnchorID == 0:
		return Invalid("placement %q needs anchor_id", at.Position)
	case errors.Is(err, rank.ErrAnchor):
		return Invalid("item %d is not in list %d", at.AnchorID, listID)
	case errors.Is(err, rank.ErrPlacement):
		return Invalid("%v", err)
	}
	return fmt.Errorf("place items in list %d: %w", listID, err)
}
