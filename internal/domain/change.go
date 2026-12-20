package domain

import "slices"

type Entity string

const (
	EntityList   Entity = "list"
	EntityItem   Entity = "item"
	EntityStatus Entity = "status"
)

type Op string

const (
	OpCreated Op = "created"
	OpUpdated Op = "updated"
	OpDeleted Op = "deleted"
	OpResync  Op = "resync"
)

// Change is one committed change reported by a store. A created or updated
// record comes with the record as stored right after the change, in the
// field that matches Entity; a deleted one carries only its ref. An item
// moved to another list names the list it left in PreviousListID.
type Change struct {
	Entity         Entity
	Op             Op
	ListID         int64
	Ref            string
	PreviousListID int64
	List           *List
	Item           *Item
	Status         *Status
}

type ChangeScope struct {
	AllLists bool
	ListIDs  []int64
}

func (c Change) InScope(scope ChangeScope) bool {
	if c.Op == OpResync || c.Entity != EntityItem || scope.AllLists {
		return true
	}
	return slices.Contains(scope.ListIDs, c.ListID) || (c.PreviousListID != 0 && slices.Contains(scope.ListIDs, c.PreviousListID))
}
