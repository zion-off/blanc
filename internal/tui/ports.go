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
	return Services{Lists: listsByID{svc.Lists}, Items: itemsByID{svc.Items}, Statuses: svc.Statuses, Assignees: svc.Assignees, Actions: svc.Actions, CheckLimit: svc.CheckLimit, Changes: svc.Changes}
}

// itemsByID serves the id-based ItemService with the app's item service,
// which takes the records the caller holds, by reading each record before
// it writes it.
type itemsByID struct{ items *app.Items }

func (s itemsByID) ByList(ctx context.Context, listID int64, filter domain.ItemFilter) ([]domain.Item, error) {
	return s.items.ByList(ctx, listID, filter)
}

func (s itemsByID) Add(ctx context.Context, listID int64, draft domain.ItemDraft, at domain.Placement) (domain.Item, error) {
	return first(s.items.Add(ctx, listID, at, []domain.ItemDraft{draft}))
}

func (s itemsByID) Update(ctx context.Context, id int64, patch domain.ItemPatch) (domain.Item, error) {
	return s.with(ctx, id, func(it domain.Item) (domain.ItemsWritten, error) {
		return s.items.Update(ctx, []domain.Item{it}, patch)
	})
}

func (s itemsByID) Toggle(ctx context.Context, id int64) (domain.Item, error) {
	return s.with(ctx, id, func(it domain.Item) (domain.ItemsWritten, error) { return s.items.Toggle(ctx, it) })
}

func (s itemsByID) Move(ctx context.Context, id int64, at domain.Placement) (domain.Item, error) {
	return s.with(ctx, id, func(it domain.Item) (domain.ItemsWritten, error) { return s.items.Move(ctx, it, at) })
}

func (s itemsByID) MoveToList(ctx context.Context, id, listID int64, at domain.Placement) (domain.Item, error) {
	return s.with(ctx, id, func(it domain.Item) (domain.ItemsWritten, error) { return s.items.MoveToList(ctx, it, listID, at) })
}

func (s itemsByID) Delete(ctx context.Context, id int64) error {
	it, err := s.items.Get(ctx, id)
	if err != nil {
		return err
	}
	return s.items.Delete(ctx, []domain.Item{it})
}

func (s itemsByID) with(ctx context.Context, id int64, write func(domain.Item) (domain.ItemsWritten, error)) (domain.Item, error) {
	it, err := s.items.Get(ctx, id)
	if err != nil {
		return domain.Item{}, err
	}
	return first(write(it))
}

func first(written domain.ItemsWritten, err error) (domain.Item, error) {
	if err != nil {
		return domain.Item{}, err
	}
	return written.Items[0], nil
}

// listsByID serves the id-based ListService with the app's list service,
// which takes the list the caller holds, by reading the list first.
type listsByID struct{ *app.Lists }

func (s listsByID) Update(ctx context.Context, id int64, patch domain.ListPatch) (domain.List, error) {
	l, err := s.Get(ctx, id)
	if err != nil {
		return domain.List{}, err
	}
	return s.Lists.Update(ctx, l, patch)
}

func (s listsByID) SetArchived(ctx context.Context, id int64, archived bool) (domain.List, error) {
	l, err := s.Get(ctx, id)
	if err != nil {
		return domain.List{}, err
	}
	return s.Lists.SetArchived(ctx, l, archived)
}

func (s listsByID) Delete(ctx context.Context, id int64) error {
	l, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	return s.Lists.Delete(ctx, l)
}
