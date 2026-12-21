package tui

import (
	"strconv"

	"github.com/zion-off/blanc/internal/domain"
)

// onChange applies a change of the store's feed and returns what still has
// to be read. Changes arrive only once the first load is in. A change the
// protocol does not allow cannot be patched in, so the view reads everything
// again, as for a resync.
func (c *controller) onChange(change domain.Change) reloadPlan {
	c.catalog.Apply(change)
	switch {
	case change.Op == domain.OpResync:
		return everything()
	case !complete(change):
		c.log.Warn("change without its record; reading everything again", "entity", change.Entity, "op", change.Op, "ref", change.Ref)
		return everything()
	}
	return c.ws.apply(change)
}

// complete reports whether a change carries what the protocol requires: the
// record of a create or update, the id of a deleted item.
func complete(change domain.Change) bool {
	if change.Op == domain.OpDeleted {
		_, ok := deletedItem(change)
		return ok || change.Entity != domain.EntityItem
	}
	switch change.Entity {
	case domain.EntityItem:
		return change.Item != nil
	case domain.EntityList:
		return change.List != nil
	case domain.EntityStatus:
		return change.Status != nil
	}
	return true
}

func deletedItem(change domain.Change) (int64, bool) {
	id, err := strconv.ParseInt(change.Ref, 10, 64)
	return id, err == nil
}

// apply updates the copy from the record a complete change carries and
// returns what still has to be read. A change the view made itself carries a
// record no newer than the one it holds, so it changes nothing.
func (w *workspace) apply(change domain.Change) reloadPlan {
	switch change.Entity {
	case domain.EntityStatus:
		w.applyStatusChange(change)
	case domain.EntityList:
		return w.applyListChange(change)
	case domain.EntityItem:
		return w.applyItemChange(change)
	}
	return reloadPlan{}
}

func (w *workspace) applyStatusChange(change domain.Change) {
	if change.Op == domain.OpDeleted {
		w.dropStatus(change.Ref)
		return
	}
	w.putStatus(*change.Status)
}

func (w *workspace) applyListChange(change domain.Change) reloadPlan {
	switch change.Op {
	case domain.OpDeleted:
		w.dropList(change.ListID)
	case domain.OpCreated:
		w.putList(*change.List)
		w.startEmpty(change.ListID)
	default:
		return plan(false, w.putList(*change.List).added...)
	}
	return reloadPlan{}
}

func (w *workspace) applyItemChange(change domain.Change) reloadPlan {
	if change.Op == domain.OpDeleted {
		id, _ := deletedItem(change)
		return w.dropItem(change.ListID, id)
	}
	return w.putItem(*change.Item, change.PreviousListID)
}
