package tui

import (
	"strconv"

	"github.com/zion-off/blanc/internal/domain"
)

// onChange applies a change of the store's feed, notes it as activity of
// the lists it changed, shows those that were hidden and returns what still
// has to be read. Changes arrive only once the first load is in.
func (c *controller) onChange(change domain.Change) reloadPlan {
	p := c.applyChange(change)
	lists := changedLists(change)
	c.ws.hear(lists, c.now())
	p.merge(c.reveal(lists))
	return p
}

// applyChange patches a change in. A change the protocol does not allow
// cannot be patched in, so the view reads everything again, as for a
// resync.
func (c *controller) applyChange(change domain.Change) reloadPlan {
	c.catalog.Apply(change)
	switch {
	case change.Op == domain.OpResync:
		return everything()
	case !complete(change):
		c.log.Warn("change without its record; reading everything again", "entity", change.Entity, "op", change.Op, "ref", change.Ref)
		return everything()
	case change.Entity == domain.EntityStatus:
		return c.syncStatuses()
	case change.Entity == domain.EntityList && change.Op == domain.OpDeleted:
		c.dropList(change.ListID)
		return reloadPlan{}
	}
	return c.ws.apply(change)
}

// dropList forgets a deleted list: its card, its chip and what the view
// kept about its activity.
func (c *controller) dropList(id int64) {
	c.ws.dropList(id)
	c.autoHide.forget(id)
}

// syncStatuses shows the statuses of the catalog, or reads them when the
// catalog holds none.
func (c *controller) syncStatuses() reloadPlan {
	statuses, ok := c.catalog.Cached()
	if !ok {
		return reloadPlan{statuses: true}
	}
	c.ws.setStatuses(statuses)
	return reloadPlan{}
}

// showStatuses shows the statuses of a read. The catalog holds them too,
// with every change applied since, so its statuses win unless it has
// forgotten them since.
func (c *controller) showStatuses(read []domain.Status) {
	if cached, ok := c.catalog.Cached(); ok {
		read = cached
	}
	c.ws.setStatuses(read)
	c.ws.scroller.checkStatuses(c.ws.statuses)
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

// apply updates the copy of lists and items from the record a complete
// change carries and returns what still has to be read. A change the view
// made itself carries a record no newer than the one it holds, so it
// changes nothing.
func (w *workspace) apply(change domain.Change) reloadPlan {
	switch change.Entity {
	case domain.EntityList:
		return w.applyListChange(change)
	case domain.EntityItem:
		return w.applyItemChange(change)
	}
	return reloadPlan{}
}

func (w *workspace) applyListChange(change domain.Change) reloadPlan {
	switch change.Op {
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
