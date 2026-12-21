package cli

import (
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

type listView struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Assignee    string `json:"assignee"`
	Archived    bool   `json:"archived"`
	AutoArchive bool   `json:"auto_archive"`
	AutoDelete  bool   `json:"auto_delete"`
	domain.Authorship
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	ArchivedAt *time.Time `json:"archived_at"`
	ActivityAt time.Time  `json:"activity_at"`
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

type actionView struct {
	Source string           `json:"source"`
	ID     string           `json:"id"`
	Label  string           `json:"label"`
	Input  *actionInputView `json:"input,omitempty"`
}

type actionInputView struct {
	Prompt  string `json:"prompt"`
	Default string `json:"default"`
}

type runView struct {
	Message string `json:"message"`
}

type changeView struct {
	Entity         domain.Entity `json:"entity"`
	Op             domain.Op     `json:"op"`
	ListID         int64         `json:"list_id"`
	Ref            string        `json:"ref"`
	PreviousListID int64         `json:"previous_list_id,omitempty"`
}

func newListView(l domain.List) listView {
	return listView{
		ID: l.ID, Name: l.Name, Assignee: l.Assignee, Archived: l.Archived,
		AutoArchive: l.AutoArchive, AutoDelete: l.AutoDelete, Authorship: l.Authorship,
		CreatedAt: l.CreatedAt, UpdatedAt: l.UpdatedAt, ArchivedAt: optionalTime(l.ArchivedAt), ActivityAt: l.ActivityAt,
	}
}

// optionalTime is nil for the zero time, so JSON shows null.
func optionalTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

type retentionPeriodView struct {
	Days    int  `json:"days"`
	Default bool `json:"default"`
}

type retentionView struct {
	ArchiveAfter retentionPeriodView `json:"archive_after"`
	DeleteAfter  retentionPeriodView `json:"delete_after"`
}

func newRetentionView(p app.RetentionPolicy) retentionView {
	return retentionView{
		ArchiveAfter: retentionPeriodView(p.ArchiveAfter),
		DeleteAfter:  retentionPeriodView(p.DeleteAfter),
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
	return changeView{Entity: c.Entity, Op: c.Op, ListID: c.ListID, Ref: c.Ref, PreviousListID: c.PreviousListID}
}

func actionViews(actions []app.Action) []actionView {
	views := make([]actionView, 0, len(actions))
	for _, a := range actions {
		view := actionView{Source: a.Source, ID: a.ID, Label: a.Label}
		if a.Input != nil {
			view.Input = &actionInputView{Prompt: a.Input.Prompt, Default: a.Input.Default}
		}
		views = append(views, view)
	}
	return views
}

func itemViews(items []domain.Item) []itemView {
	views := make([]itemView, 0, len(items))
	for _, it := range items {
		views = append(views, newItemView(it))
	}
	return views
}
