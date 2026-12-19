package cli

import (
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

type listView struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Assignee string `json:"assignee"`
	Archived bool   `json:"archived"`
	domain.Authorship
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type listSummaryView struct {
	listView
	Open   int `json:"open"`
	Active int `json:"active"`
	Closed int `json:"closed"`
	Total  int `json:"total"`
}

type itemView struct {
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

type statusView struct {
	Key      string          `json:"key"`
	Name     string          `json:"name"`
	Category domain.Category `json:"category"`
	Builtin  bool            `json:"builtin"`
}

type changeView struct {
	Entity domain.Entity `json:"entity"`
	Op     domain.Op     `json:"op"`
	ListID int64         `json:"list_id"`
	Ref    string        `json:"ref"`
}

func newListView(l domain.List) listView {
	return listView{
		ID: l.ID, Name: l.Name, Assignee: l.Assignee, Archived: l.Archived, Authorship: l.Authorship,
		CreatedAt: l.CreatedAt, UpdatedAt: l.UpdatedAt,
	}
}

func newListSummaryView(s domain.ListSummary) listSummaryView {
	return listSummaryView{listView: newListView(s.List), Open: s.Open, Active: s.Active, Closed: s.Closed, Total: s.Total()}
}

func newItemView(it domain.Item) itemView {
	return itemView{
		ID: it.ID, ListID: it.ListID, Title: it.Title, Notes: it.Notes, Status: it.Status,
		Assignee: it.Assignee, Rank: it.Rank, Authorship: it.Authorship,
		CreatedAt: it.CreatedAt, UpdatedAt: it.UpdatedAt,
	}
}

func newStatusView(s domain.Status) statusView {
	return statusView{Key: s.Key, Name: s.Name, Category: s.Category, Builtin: s.Builtin}
}

func newChangeView(c domain.Change) changeView {
	return changeView{Entity: c.Entity, Op: c.Op, ListID: c.ListID, Ref: c.Ref}
}

func itemViews(items []domain.Item) []itemView {
	views := make([]itemView, 0, len(items))
	for _, it := range items {
		views = append(views, newItemView(it))
	}
	return views
}
