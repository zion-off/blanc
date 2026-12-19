package domain

import "time"

const (
	EventListCreated       = "list.created"
	EventListUpdated       = "list.updated"
	EventListDeleted       = "list.deleted"
	EventListArchived      = "list.archived"
	EventListUnarchived    = "list.unarchived"
	EventItemCreated       = "item.created"
	EventItemUpdated       = "item.updated"
	EventItemStatusChanged = "item.status_changed"
	EventItemMoved         = "item.moved"
	EventItemDeleted       = "item.deleted"
	EventStatusCreated     = "status.created"
	EventStatusDeleted     = "status.deleted"
)

func EventNames() []string {
	return []string{
		EventListCreated, EventListUpdated, EventListDeleted, EventListArchived, EventListUnarchived,
		EventItemCreated, EventItemUpdated, EventItemStatusChanged, EventItemMoved, EventItemDeleted,
		EventStatusCreated, EventStatusDeleted,
	}
}

type Event struct {
	Name           string
	At             time.Time
	Author         Author
	List           *List
	Item           *Item
	Status         *Status
	PreviousStatus string
	PreviousListID int64
	PreviousList   *List
	PreviousItem   *Item
}
