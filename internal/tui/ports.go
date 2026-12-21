package tui

import (
	"context"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

// ListService writes the lists the view holds and returns them as stored.
type ListService interface {
	Summaries(ctx context.Context) ([]domain.ListSummary, error)
	Create(ctx context.Context, name, assignee string) (domain.List, error)
	Update(ctx context.Context, held domain.List, patch domain.ListPatch) (domain.List, error)
	SetArchived(ctx context.Context, held domain.List, archived bool) (domain.List, error)
	Delete(ctx context.Context, held domain.List) error
}

// ItemService reads the items of many lists at once and writes the items
// the view holds, returning every record the write changed.
type ItemService interface {
	ByLists(ctx context.Context, scope domain.ListScope, filter domain.ItemFilter) ([]domain.ListItems, error)
	Add(ctx context.Context, listID int64, at domain.Placement, drafts []domain.ItemDraft) (domain.ItemsWritten, error)
	Update(ctx context.Context, held []domain.Item, patch domain.ItemPatch) (domain.ItemsWritten, error)
	Toggle(ctx context.Context, held domain.Item) (domain.ItemsWritten, error)
	Move(ctx context.Context, held domain.Item, at domain.Placement) (domain.ItemsWritten, error)
	MoveToList(ctx context.Context, held domain.Item, listID int64, at domain.Placement) (domain.ItemsWritten, error)
	Delete(ctx context.Context, held []domain.Item) error
}

// StatusService keeps a catalog of statuses in memory. The view hands it
// every change of the feed, so its writes never look a status up again,
// and shows the statuses the catalog holds.
type StatusService interface {
	All(ctx context.Context) ([]domain.Status, error)
	Refresh(ctx context.Context) ([]domain.Status, error)
	Add(ctx context.Context, key, name string, category domain.Category) (domain.Status, error)
	statusCatalog
}

// statusCatalog is the catalog of statuses the view shows: it takes every
// change of the store's feed and answers from memory.
type statusCatalog interface {
	Apply(change domain.Change)
	Cached() ([]domain.Status, bool)
}

type AssigneeService interface {
	Suggest(ctx context.Context, subject app.Subject, query string) <-chan app.SuggestionUpdate
}

// RetentionService applies the store's retention rules until the context
// ends.
type RetentionService interface {
	Keep(ctx context.Context)
}

type Services struct {
	Lists      ListService
	Items      ItemService
	Statuses   StatusService
	Assignees  AssigneeService
	Actions    app.ActionProvider
	CheckLimit func() time.Duration
	Changes    app.ChangeFeed
	Retention  RetentionService
}

func servicesFrom(svc *app.Services) Services {
	return Services{Lists: svc.Lists, Items: svc.Items, Statuses: svc.Statuses, Assignees: svc.Assignees, Actions: svc.Actions, CheckLimit: svc.CheckLimit, Changes: svc.Changes, Retention: svc.Retention}
}
