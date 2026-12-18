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
	ByList(ctx context.Context, listID int64, filter domain.ItemFilter) ([]domain.Item, error)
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
	all, err := a.items.ByList(ctx, listID, domain.ItemFilter{})
	if err != nil {
		return "", false, err
	}
	if start, end, tie := tieAround(all, at, moving); end-start > 1 {
		if err := a.spreadTie(ctx, listID, all, start, end, tie, at.AnchorID); err != nil {
			return "", false, err
		}
		if all, err = a.items.ByList(ctx, listID, domain.ItemFilter{}); err != nil {
			return "", false, err
		}
		reranked = true
	}
	lower, upper, err := bounds(without(all, moving), at)
	if err != nil {
		return "", false, err
	}
	key, err = rank.Between(lower, upper)
	return key, reranked, rankError(listID, err)
}

func (a rankAllocator) spreadTie(ctx context.Context, listID int64, all []domain.Item, start, end int, tie string, anchorID int64) error {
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
		return rankError(listID, err)
	}
	now := a.clock.Now()
	for _, i := range orderPreservingWrites(keys, tie) {
		it := group[i]
		next := it
		next.Place(it.ListID, keys[i], now)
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

func rankError(listID int64, err error) error {
	switch {
	case errors.Is(err, rank.ErrInvalidKey):
		return fmt.Errorf("list %d holds an item with a corrupt rank: %w", listID, err)
	case errors.Is(err, rank.ErrOrder):
		return domain.Conflict("list", strconv.FormatInt(listID, 10))
	}
	return err
}

func tieAround(all []domain.Item, at domain.Placement, moving int64) (start, end int, tie string) {
	if at.Kind != domain.PlacedBefore && at.Kind != domain.PlacedAfter {
		return 0, 0, ""
	}
	siblings := without(all, moving)
	idx := indexOf(siblings, at.AnchorID)
	if idx < 0 {
		return 0, 0, ""
	}
	next := idx + 1
	if at.Kind == domain.PlacedBefore {
		next = idx - 1
	}
	if next < 0 || next >= len(siblings) || siblings[next].Rank != siblings[idx].Rank {
		return 0, 0, ""
	}
	tie = siblings[idx].Rank
	start = indexOf(all, at.AnchorID)
	for start > 0 && all[start-1].Rank == tie {
		start--
	}
	end = start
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

func without(items []domain.Item, id int64) []domain.Item {
	out := make([]domain.Item, 0, len(items))
	for _, it := range items {
		if it.ID != id {
			out = append(out, it)
		}
	}
	return out
}

func bounds(siblings []domain.Item, at domain.Placement) (lower, upper string, err error) {
	switch at.Kind {
	case domain.PlacedTop:
		if len(siblings) > 0 {
			upper = siblings[0].Rank
		}
	case domain.PlacedBottom:
		if len(siblings) > 0 {
			lower = siblings[len(siblings)-1].Rank
		}
	case domain.PlacedBefore, domain.PlacedAfter:
		idx := indexOf(siblings, at.AnchorID)
		if idx < 0 {
			return "", "", domain.Invalid("item %d is not in this list", at.AnchorID)
		}
		lower, upper = neighbours(siblings, idx, at.Kind == domain.PlacedBefore)
	}
	return lower, upper, nil
}

func neighbours(siblings []domain.Item, idx int, before bool) (lower, upper string) {
	if before {
		if idx > 0 {
			lower = siblings[idx-1].Rank
		}
		return lower, siblings[idx].Rank
	}
	if idx+1 < len(siblings) {
		upper = siblings[idx+1].Rank
	}
	return siblings[idx].Rank, upper
}

func indexOf(items []domain.Item, id int64) int {
	for i, it := range items {
		if it.ID == id {
			return i
		}
	}
	return -1
}
