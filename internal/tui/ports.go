package tui

import (
	"context"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

type ListService interface {
	Summaries(ctx context.Context) ([]domain.ListSummary, error)
	Find(ctx context.Context, ref string) (domain.List, error)
	Create(ctx context.Context, name, assignee string) (domain.List, error)
	Update(ctx context.Context, id int64, patch domain.ListPatch) (domain.List, error)
	SetArchived(ctx context.Context, id int64, archived bool) (domain.List, error)
	Delete(ctx context.Context, id int64) error
}

type ItemService interface {
	ByList(ctx context.Context, listID int64, filter domain.ItemFilter) ([]domain.Item, error)
	Add(ctx context.Context, listID int64, draft domain.ItemDraft, at domain.Placement) (domain.Item, error)
	Update(ctx context.Context, id int64, patch domain.ItemPatch) (domain.Item, error)
	Toggle(ctx context.Context, id int64) (domain.Item, error)
	Move(ctx context.Context, id int64, at domain.Placement) (domain.Item, error)
	MoveToList(ctx context.Context, id, listID int64, at domain.Placement) (domain.Item, error)
	Delete(ctx context.Context, id int64) error
}

type StatusService interface {
	All(ctx context.Context) ([]domain.Status, error)
	Add(ctx context.Context, key, name string, category domain.Category) (domain.Status, error)
}

type AssigneeService interface {
	Suggest(ctx context.Context, subject app.Subject, query string) <-chan app.SuggestionUpdate
}

type Services struct {
	Lists      ListService
	Items      ItemService
	Statuses   StatusService
	Assignees  AssigneeService
	Actions    app.ActionProvider
	CheckLimit func() time.Duration
	Changes    app.ChangeFeed
}

func servicesFrom(svc *app.Services) Services {
	return Services{Lists: svc.Lists, Items: svc.Items, Statuses: svc.Statuses, Assignees: svc.Assignees, Actions: svc.Actions, CheckLimit: svc.CheckLimit, Changes: svc.Changes}
}
