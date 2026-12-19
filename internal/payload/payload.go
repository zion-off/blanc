package payload

import (
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

type List struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Assignee string `json:"assignee"`
	Archived bool   `json:"archived"`
	domain.Authorship
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Item struct {
	ID       int64  `json:"id"`
	ListID   int64  `json:"list_id"`
	Title    string `json:"title"`
	Notes    string `json:"notes"`
	Status   string `json:"status"`
	Assignee string `json:"assignee"`
	Rank     string `json:"rank"`
	domain.Authorship
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Status struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Builtin  bool   `json:"builtin"`
}

type Event struct {
	Event          string    `json:"event"`
	Time           time.Time `json:"time"`
	Author         string    `json:"author"`
	List           *List     `json:"list,omitempty"`
	Item           *Item     `json:"item,omitempty"`
	Status         *Status   `json:"status,omitempty"`
	PreviousStatus string    `json:"previous_status,omitempty"`
	PreviousListID int64     `json:"previous_list_id,omitempty"`
}

func FromEvent(e domain.Event) Event {
	return Event{
		Event: e.Name, Time: e.At.UTC(), Author: e.Author.String(),
		List: FromList(e.List), Item: FromItem(e.Item), Status: fromStatus(e.Status),
		PreviousStatus: e.PreviousStatus, PreviousListID: e.PreviousListID,
	}
}

func FromList(l *domain.List) *List {
	if l == nil {
		return nil
	}
	return &List{
		ID: l.ID, Name: l.Name, Assignee: l.Assignee, Archived: l.Archived, Authorship: l.Authorship,
		CreatedAt: l.CreatedAt.UTC(), UpdatedAt: l.UpdatedAt.UTC(),
	}
}

func FromItem(it *domain.Item) *Item {
	if it == nil {
		return nil
	}
	return &Item{
		ID: it.ID, ListID: it.ListID, Title: it.Title, Notes: it.Notes, Status: it.Status,
		Assignee: it.Assignee, Rank: it.Rank, Authorship: it.Authorship,
		CreatedAt: it.CreatedAt.UTC(), UpdatedAt: it.UpdatedAt.UTC(),
	}
}

func fromStatus(s *domain.Status) *Status {
	if s == nil {
		return nil
	}
	return &Status{Key: s.Key, Name: s.Name, Category: string(s.Category), Builtin: s.Builtin}
}
