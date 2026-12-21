package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/rank"
)

type rankedItems interface {
	ByLists(ctx context.Context, scope domain.ListScope, filter domain.ItemFilter) ([]domain.ListItems, error)
	Update(ctx context.Context, item domain.Item, readAt time.Time) error
}

type rankAllocator struct {
	items rankedItems
	clock Clock
	log   *slog.Logger
}

// allocate returns a rank for placing an item at `at` in a list, leaving
// out the item being moved. When the anchor shares its rank with a
// neighbour there is no room beside it, so the tied items get distinct
// ranks first; reranked then reports that stored items were rewritten.
func (a rankAllocator) allocate(ctx context.Context, listID int64, at domain.Placement, moving int64) (key string, reranked bool, err error) {
	all, err := a.itemsOf(ctx, listID)
	if err != nil {
		return "", false, err
	}
	plan, err := placeIn(all, at, moving)
	if err != nil {
		return "", false, rankError(listID, at.AnchorID, err)
	}
	if len(plan.Rewrites) == 0 {
		return plan.Ranks[0], false, nil
	}
	if err := a.spreadTie(ctx, listID, all, plan.Rewrites, moving, at.AnchorID); err != nil {
		return "", false, err
	}
	if all, err = a.itemsOf(ctx, listID); err != nil {
		return "", false, err
	}
	if plan, err = placeIn(all, at, moving); err != nil {
		return "", false, rankError(listID, at.AnchorID, err)
	}
	if len(plan.Rewrites) > 0 {
		return "", false, domain.Conflict("list", strconv.FormatInt(listID, 10))
	}
	return plan.Ranks[0], true, nil
}

func (a rankAllocator) itemsOf(ctx context.Context, listID int64) ([]domain.Item, error) {
	lists, err := a.items.ByLists(ctx, domain.ListsOf(listID), domain.ItemFilter{})
	if err != nil {
		return nil, err
	}
	return lists[0].Items, nil
}

func placeIn(all []domain.Item, at domain.Placement, moving int64) (rank.Plan, error) {
	siblings := make([]rank.Ranked, 0, len(all))
	for _, it := range all {
		if it.ID != moving {
			siblings = append(siblings, rank.Ranked{ID: it.ID, Rank: it.Rank})
		}
	}
	return rank.Place(siblings, rankPlacement(at), 1)
}

func rankPlacement(at domain.Placement) rank.Placement {
	switch at.Kind {
	case domain.PlacedTop:
		return rank.Placement{Position: rank.Top}
	case domain.PlacedBefore:
		return rank.Placement{Position: rank.Before, AnchorID: at.AnchorID}
	case domain.PlacedAfter:
		return rank.Placement{Position: rank.After, AnchorID: at.AnchorID}
	}
	return rank.Placement{Position: rank.Bottom}
}

// spreadTie gives the tied run that the plan's rewrites belong to distinct
// ranks, one write at a time. The moved item still holds its old rank until
// it moves, so it is respaced with the run when it borders it, and the list
// keeps its order after every write.
func (a rankAllocator) spreadTie(ctx context.Context, listID int64, all []domain.Item, rewrites []rank.Ranked, moving, anchorID int64) error {
	start, end, tie := tiedRun(all, rewrites, moving)
	group := all[start:end]
	lower, upper := "", ""
	if start > 0 {
		lower = all[start-1].Rank
	}
	if end < len(all) {
		upper = all[end].Rank
	}
	keys, err := rank.Spread(lower, upper, len(group))
	if err != nil {
		return rankError(listID, anchorID, err)
	}
	now := a.clock.Now()
	for _, i := range orderPreservingWrites(keys, tie) {
		it := group[i]
		next := it
		next.Rerank(keys[i], now)
		if err := a.items.Update(ctx, next, it.UpdatedAt); err != nil {
			if errors.Is(err, domain.ErrNotFound) && it.ID != anchorID {
				return domain.Conflict("item", strconv.FormatInt(it.ID, 10))
			}
			return err
		}
	}
	a.log.InfoContext(ctx, "tied ranks spread out", "list_id", listID, "rank", tie, "items", len(group), "anchor_id", anchorID)
	return nil
}

// tiedRun returns the bounds in all of the run of items that share the
// rank of the rewritten ones, with the moved item when it borders the run.
func tiedRun(all []domain.Item, rewrites []rank.Ranked, moving int64) (start, end int, tie string) {
	start, end = indexOf(all, rewrites[0].ID), indexOf(all, rewrites[len(rewrites)-1].ID)+1
	tie = all[start].Rank
	for start > 0 && all[start-1].Rank == tie {
		start--
	}
	for end < len(all) && all[end].Rank == tie {
		end++
	}
	if start > 0 && all[start-1].ID == moving {
		start--
	}
	if end < len(all) && all[end].ID == moving {
		end++
	}
	return start, end, tie
}

// orderPreservingWrites orders the writes of a re-rank so that the list
// stays in (rank, id) order after each one: keys below the old tied rank go
// out in ascending order and keys above it in descending order, so every
// moved item leaves the tie on the side where it already sorted.
func orderPreservingWrites(keys []string, tie string) []int {
	order := make([]int, 0, len(keys))
	for i, key := range keys {
		if key < tie {
			order = append(order, i)
		}
	}
	for i := len(keys) - 1; i >= 0; i-- {
		if keys[i] > tie {
			order = append(order, i)
		}
	}
	return order
}

func rankError(listID, anchorID int64, err error) error {
	switch {
	case errors.Is(err, rank.ErrAnchor):
		return domain.Invalid("item %d is not in this list", anchorID)
	case errors.Is(err, rank.ErrInvalidKey):
		return fmt.Errorf("list %d holds an item with a corrupt rank: %w", listID, err)
	case errors.Is(err, rank.ErrOrder):
		return domain.Conflict("list", strconv.FormatInt(listID, 10))
	}
	return err
}

func indexOf(items []domain.Item, id int64) int {
	for i, it := range items {
		if it.ID == id {
			return i
		}
	}
	return -1
}
