package app

import (
	"context"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/rank"
)

type orderedItems interface {
	ByList(ctx context.Context, listID int64, filter domain.ItemFilter) ([]domain.Item, error)
}

type rankAllocator struct {
	items orderedItems
}

func (a rankAllocator) allocate(ctx context.Context, listID int64, at domain.Placement, moving int64) (string, error) {
	all, err := a.items.ByList(ctx, listID, domain.ItemFilter{})
	if err != nil {
		return "", err
	}
	siblings := make([]domain.Item, 0, len(all))
	for _, it := range all {
		if it.ID != moving {
			siblings = append(siblings, it)
		}
	}
	lower, upper, err := bounds(siblings, at)
	if err != nil {
		return "", err
	}
	return rank.Between(lower, upper)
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
	anchor := siblings[idx].Rank
	if before {
		upper = anchor
		for i := idx - 1; i >= 0; i-- {
			if siblings[i].Rank < anchor {
				lower = siblings[i].Rank
				break
			}
		}
		return lower, upper
	}
	lower = anchor
	for i := idx + 1; i < len(siblings); i++ {
		if siblings[i].Rank > anchor {
			upper = siblings[i].Rank
			break
		}
	}
	return lower, upper
}

func indexOf(items []domain.Item, id int64) int {
	for i, it := range items {
		if it.ID == id {
			return i
		}
	}
	return -1
}
