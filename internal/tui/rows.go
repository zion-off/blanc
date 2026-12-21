package tui

import (
	"cmp"
	"slices"
	"time"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/rank"
)

// rowEdit changes the rows of a list. Edits are pure, so one made while a
// read is on its way can be replayed on the read's answer.
type rowEdit func(rows []domain.Item) []domain.Item

func itemOrder(a, b domain.Item) int {
	if c := cmp.Compare(a.Rank, b.Rank); c != 0 {
		return c
	}
	return cmp.Compare(a.ID, b.ID)
}

func rowIndex(rows []domain.Item, id int64) int {
	return slices.IndexFunc(rows, func(it domain.Item) bool { return it.ID == id })
}

// putRow stores the record of an item unless the rows hold the same or a
// newer one, which is how the echo of the view's own write is dropped. The
// item goes to its place in (rank, id) order.
func putRow(rows []domain.Item, it domain.Item) []domain.Item {
	i := rowIndex(rows, it.ID)
	if i >= 0 && !it.UpdatedAt.After(rows[i].UpdatedAt) {
		return rows
	}
	rows = slices.Clone(rows)
	if i >= 0 {
		rows = slices.Delete(rows, i, i+1)
	}
	return insertRow(rows, it)
}

func insertRow(rows []domain.Item, it domain.Item) []domain.Item {
	at, _ := slices.BinarySearchFunc(rows, it, itemOrder)
	return slices.Insert(rows, at, it)
}

// dropRow removes an item. A zero asOf removes it for good (a delete);
// otherwise only a record no newer than asOf goes, so a stale move cannot
// remove an item that came back since.
func dropRow(rows []domain.Item, id int64, asOf time.Time) []domain.Item {
	i := rowIndex(rows, id)
	if i < 0 || (!asOf.IsZero() && rows[i].UpdatedAt.After(asOf)) {
		return rows
	}
	return slices.Delete(slices.Clone(rows), i, i+1)
}

// placeRow moves an item where the placement says before the store has
// ranked it. It ranks the item the way the store will, with the shared
// placement algorithm over the other rows, so the rows stay in (rank, id)
// order; siblings in a tie the placement lands in get the ranks the store
// spreads them to. Rows that cannot take the placement stay as they are.
func placeRow(rows []domain.Item, id int64, at domain.Placement) []domain.Item {
	i := rowIndex(rows, id)
	if i < 0 {
		return rows
	}
	moved := rows[i]
	siblings := slices.Delete(slices.Clone(rows), i, i+1)
	ranked := make([]rank.Ranked, len(siblings))
	for j, s := range siblings {
		ranked[j] = rank.Ranked{ID: s.ID, Rank: s.Rank}
	}
	plan, err := rank.Place(ranked, rankPlacement(at), 1)
	if err != nil {
		return rows
	}
	for _, rw := range plan.Rewrites {
		siblings[rowIndex(siblings, rw.ID)].Rank = rw.Rank
	}
	moved.Rank = plan.Ranks[0]
	return insertRow(siblings, moved)
}

// rankPlacement is a placement in the terms of the shared ranking
// algorithm.
func rankPlacement(at domain.Placement) rank.Placement {
	return rank.Placement{Position: rank.Position(at.Position()), AnchorID: at.AnchorID}
}

// placementOf tells the store where an item stands in rows, relative to
// the nearest neighbour whose place the store already has (one not in
// unsaved).
func placementOf(rows []domain.Item, id int64, unsaved func(int64) bool) domain.Placement {
	i := rowIndex(rows, id)
	for j := i - 1; j >= 0; j-- {
		if !unsaved(rows[j].ID) {
			return domain.PlaceAfter(rows[j].ID)
		}
	}
	for j := i + 1; j < len(rows); j++ {
		if !unsaved(rows[j].ID) {
			return domain.PlaceBefore(rows[j].ID)
		}
	}
	return domain.PlaceTop()
}

type itemCounts struct{ open, active, closed int }

func tally(rows []domain.Item, book *statusBook) itemCounts {
	var n itemCounts
	for _, it := range rows {
		switch book.get(it.Status).Category {
		case domain.CategoryActive:
			n.active++
		case domain.CategoryClosed:
			n.closed++
		default:
			n.open++
		}
	}
	return n
}

func (n itemCounts) into(s domain.ListSummary) domain.ListSummary {
	s.Open, s.Active, s.Closed = n.open, n.active, n.closed
	return s
}
