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

type Change struct {
	Entity Entity
	Op     Op
	ListID int64
	Ref    string
}

type ChangeScope struct {
	AllLists bool
	ListIDs  []int64
}

func (c Change) InScope(scope ChangeScope) bool {
	if c.Op == OpResync || c.Entity != EntityItem {
		return true
	}
	return scope.AllLists || slices.Contains(scope.ListIDs, c.ListID)
}
