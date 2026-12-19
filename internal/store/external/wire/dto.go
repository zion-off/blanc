package wire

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

type ListSummary struct {
	List
	Open   int `json:"open"`
	Active int `json:"active"`
	Closed int `json:"closed"`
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
	Position int    `json:"position"`
}

type Filter struct {
	Statuses []string `json:"statuses,omitempty"`
	Assignee string   `json:"assignee,omitempty"`
	Text     string   `json:"text,omitempty"`
}

type Change struct {
	Entity string `json:"entity"`
	Op     string `json:"op"`
	ListID int64  `json:"list_id"`
	Ref    string `json:"ref"`
}

type Scope struct {
	AllLists bool    `json:"all_lists"`
	ListIDs  []int64 `json:"list_ids"`
}

func ListFromDomain(l domain.List) List {
	return List{
		ID: l.ID, Name: l.Name, Assignee: l.Assignee, Archived: l.Archived, Authorship: l.Authorship,
		CreatedAt: l.CreatedAt, UpdatedAt: l.UpdatedAt,
	}
}

func (l List) ToDomain() domain.List {
	return domain.List{
		ID: l.ID, Name: l.Name, Assignee: l.Assignee, Archived: l.Archived, Authorship: l.Authorship,
		CreatedAt: l.CreatedAt.UTC(), UpdatedAt: l.UpdatedAt.UTC(),
	}
}

func SummaryFromDomain(s domain.ListSummary) ListSummary {
	return ListSummary{List: ListFromDomain(s.List), Open: s.Open, Active: s.Active, Closed: s.Closed}
}

func (s ListSummary) ToDomain() domain.ListSummary {
	return domain.ListSummary{List: s.List.ToDomain(), Open: s.Open, Active: s.Active, Closed: s.Closed}
}

func ItemFromDomain(it domain.Item) Item {
	return Item{
		ID: it.ID, ListID: it.ListID, Title: it.Title, Notes: it.Notes, Status: it.Status,
		Assignee: it.Assignee, Rank: it.Rank, Authorship: it.Authorship,
		CreatedAt: it.CreatedAt, UpdatedAt: it.UpdatedAt,
	}
}

func (it Item) ToDomain() domain.Item {
	return domain.Item{
		ID: it.ID, ListID: it.ListID, Title: it.Title, Notes: it.Notes, Status: it.Status,
		Assignee: it.Assignee, Rank: it.Rank, Authorship: it.Authorship,
		CreatedAt: it.CreatedAt.UTC(), UpdatedAt: it.UpdatedAt.UTC(),
	}
}

func StatusFromDomain(s domain.Status) Status {
	return Status{Key: s.Key, Name: s.Name, Category: string(s.Category), Builtin: s.Builtin, Position: s.Position}
}

func (s Status) ToDomain() domain.Status {
	return domain.Status{Key: s.Key, Name: s.Name, Category: domain.Category(s.Category), Builtin: s.Builtin, Position: s.Position}
}

func FilterFromDomain(f domain.ItemFilter) Filter {
	return Filter{Statuses: f.Statuses, Assignee: f.Assignee, Text: f.Text}
}

func (f Filter) ToDomain() domain.ItemFilter {
	return domain.ItemFilter{Statuses: f.Statuses, Assignee: f.Assignee, Text: f.Text}
}

func ChangeFromDomain(c domain.Change) Change {
	return Change{Entity: string(c.Entity), Op: string(c.Op), ListID: c.ListID, Ref: c.Ref}
}

func (c Change) ToDomain() domain.Change {
	return domain.Change{Entity: domain.Entity(c.Entity), Op: domain.Op(c.Op), ListID: c.ListID, Ref: c.Ref}
}

func ScopeFromDomain(s domain.ChangeScope) Scope {
	return Scope{AllLists: s.AllLists, ListIDs: append([]int64{}, s.ListIDs...)}
}

func (s Scope) ToDomain() domain.ChangeScope {
	return domain.ChangeScope{AllLists: s.AllLists, ListIDs: s.ListIDs}
}

func StatusesFromDomain(in []domain.Status) []Status {
	out := make([]Status, len(in))
	for i, s := range in {
		out[i] = StatusFromDomain(s)
	}
	return out
}
