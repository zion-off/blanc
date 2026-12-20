package sqlite

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/rank"
)

// move works out the rank of an item that moves to the list target, at a
// placement or the bottom.
func (b *itemBatch) move(ctx context.Context, it domain.Item, target int64, at *domain.Placement, stamp time.Time) (string, error) {
	placement := domain.PlaceBottom()
	if at != nil {
		placement = *at
	}
	if (placement.Kind == domain.PlacedBefore || placement.Kind == domain.PlacedAfter) && placement.AnchorID == it.ID {
		return "", domain.Invalid("item %d cannot be placed next to itself", it.ID)
	}
	if target != it.ListID {
		if err := b.requireList(ctx, target); err != nil {
			return "", err
		}
	}
	ranks, err := b.place(ctx, target, placement, it.ID, 1, stamp)
	if err != nil {
		return "", err
	}
	return ranks[0], nil
}

// place returns the ranks of n items put into a list at a placement, with
// rank.Place over the other items of the list. When the place sits inside
// a tie, it first gives the tied items the distinct ranks Place chose for
// them, stamped one microsecond after the later of their own updated_at
// and stamp.
func (b *itemBatch) place(ctx context.Context, listID int64, at domain.Placement, moving int64, n int, stamp time.Time) ([]string, error) {
	siblings, err := b.siblings(ctx, listID, moving)
	if err != nil {
		return nil, err
	}
	placement := rankPlacement(at)
	plan, err := rank.Place(siblings, placement, n)
	if err != nil {
		return nil, placementError(listID, placement, err)
	}
	for _, rewrite := range plan.Rewrites {
		if err := b.respace(ctx, rewrite, stamp); err != nil {
			return nil, err
		}
	}
	return plan.Ranks, nil
}

func (b *itemBatch) siblings(ctx context.Context, listID, moving int64) ([]rank.Ranked, error) {
	rows, err := b.tx.QueryContext(ctx, "SELECT id, rank FROM items WHERE list_id = ? AND id <> ? ORDER BY rank, id", listID, moving)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var siblings []rank.Ranked
	for rows.Next() {
		var s rank.Ranked
		if err := rows.Scan(&s.ID, &s.Rank); err != nil {
			return nil, err
		}
		siblings = append(siblings, s)
	}
	return siblings, rows.Err()
}

func (b *itemBatch) respace(ctx context.Context, rewrite rank.Ranked, stamp time.Time) error {
	if _, ok := b.before[rewrite.ID]; !ok {
		current, err := b.load(ctx, rewrite.ID)
		if err != nil {
			return fmt.Errorf("respace item %d: %w", rewrite.ID, err)
		}
		b.before[rewrite.ID] = current.UpdatedAt
	}
	it, err := scanItem(b.tx.QueryRowContext(ctx,
		"UPDATE items SET rank = ?, updated_at = MAX(updated_at, ?) + 1 WHERE id = ? RETURNING "+itemColumns,
		rewrite.Rank, toMicro(stamp), rewrite.ID))
	if err != nil {
		return fmt.Errorf("respace item %d: %w", rewrite.ID, err)
	}
	if !slices.Contains(b.respaced, it.ID) {
		b.respaced = append(b.respaced, it.ID)
	}
	b.keep(it)
	return nil
}

func rankPlacement(at domain.Placement) rank.Placement {
	return rank.Placement{Position: rank.Position(at.Position()), AnchorID: at.AnchorID}
}

// placementError turns a failure of rank.Place into the error the protocol
// asks for: invalid for a bad placement, internal for ranks that are not
// valid keys or out of order.
func placementError(listID int64, at rank.Placement, err error) error {
	switch {
	case errors.Is(err, rank.ErrAnchor) && at.AnchorID == 0:
		return domain.Invalid("placement %q needs anchor_id", at.Position)
	case errors.Is(err, rank.ErrAnchor):
		return domain.Invalid("item %d is not in list %d", at.AnchorID, listID)
	case errors.Is(err, rank.ErrPlacement):
		return domain.Invalid("%v", err)
	}
	return fmt.Errorf("place items in list %d: %w", listID, err)
}
