package domain

import "github.com/zion-off/blanc/internal/rank"

// Ranked is the item as the rank package orders it.
func (it Item) Ranked() rank.Ranked { return rank.Ranked{ID: it.ID, Rank: it.Rank} }

// RankedItems is items as the rank package orders them, in the same order.
func RankedItems(items []Item) []rank.Ranked {
	out := make([]rank.Ranked, len(items))
	for i, it := range items {
		out[i] = it.Ranked()
	}
	return out
}

// CompareItems orders two items as their list does: by (rank, id).
func CompareItems(a, b Item) int { return rank.Compare(a.Ranked(), b.Ranked()) }
