package domain_test

import (
	"slices"
	"testing"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/rank"
)

func TestCompareItemsOrdersByRankThenID(t *testing.T) {
	items := []domain.Item{{ID: 3, Rank: "a1"}, {ID: 2, Rank: "a0"}, {ID: 1, Rank: "a1"}}
	slices.SortFunc(items, domain.CompareItems)
	want := []rank.Ranked{{ID: 2, Rank: "a0"}, {ID: 1, Rank: "a1"}, {ID: 3, Rank: "a1"}}
	if got := domain.RankedItems(items); !slices.Equal(got, want) {
		t.Errorf("sorted items = %+v, want %+v", got, want)
	}
}
