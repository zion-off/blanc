package tui

import (
	"slices"

	"github.com/zion-off/blanc/internal/domain"
)

// endOfCard is a slot past the last row; it is clamped once the card is known.
const endOfCard = 1 << 30

// shownRow is a row of a card while an item is lifted: either a row the
// card holds or the lifted item in the slot it would drop into.
type shownRow struct {
	item   domain.Item
	lifted bool
}

// lift is an item drag together with the live item it lifted. The item is
// read from the card it came from every time, so a change made elsewhere
// during the drag shows at once and a deleted item ends the lift.
type lift struct {
	drag dragState
	held domain.Item
	// from is where the item stands in its card now, or -1 once it is gone.
	from int
}

func (w *workspace) liftOf(d dragState) lift {
	l := lift{drag: d, from: -1}
	if d.kind != dragItem {
		return l
	}
	if src, ok := w.cards[d.list]; ok {
		if l.from = src.indexOf(d.item); l.from >= 0 {
			l.held = src.rows[l.from]
		}
	}
	return l
}

func (l lift) active() bool { return l.drag.draggingItem() && l.from >= 0 }

// others returns the rows of a card without the lifted item. They are what
// the lifted item is placed among.
func (l lift) others(c *card) []domain.Item {
	if !l.active() || c.list.ID != l.drag.list {
		return c.rows
	}
	rest := make([]domain.Item, 0, len(c.rows))
	for _, it := range c.rows {
		if it.ID != l.held.ID {
			rest = append(rest, it)
		}
	}
	return rest
}

// arrange returns the rows a card shows. The lifted item leaves its place,
// so the rows below it move up, and appears in its slot, so the rows from
// there on make room for it.
func (l lift) arrange(c *card) []shownRow {
	rest := l.others(c)
	shown := make([]shownRow, 0, len(rest)+1)
	for _, it := range rest {
		shown = append(shown, shownRow{item: it})
	}
	if l.active() && c.list.ID == l.drag.overList {
		at := min(max(l.drag.overIndex, 0), len(shown))
		shown = slices.Insert(shown, at, shownRow{item: l.held, lifted: true})
	}
	return shown
}

func (l lift) shownItems(c *card) []domain.Item { return itemsOf(l.arrange(c)) }

func itemsOf(rows []shownRow) []domain.Item {
	items := make([]domain.Item, len(rows))
	for i, row := range rows {
		items[i] = row.item
	}
	return items
}
