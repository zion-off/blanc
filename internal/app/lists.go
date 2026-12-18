package app

import (
	"context"
	"log/slog"
	"strconv"

	"github.com/zion-off/blanc/internal/domain"
)

type Lists struct {
	repo  ListRepository
	clock Clock
	sink  EventSink
	log   *slog.Logger
}

func NewLists(repo ListRepository, clock Clock, sink EventSink, log *slog.Logger) *Lists {
	return &Lists{repo: repo, clock: clock, sink: sink, log: log.With("component", "lists")}
}

func (s *Lists) publish(ctx context.Context, e domain.Event) {
	e.At = s.clock.Now()
	s.sink.Publish(ctx, e)
}

func (s *Lists) Create(ctx context.Context, name, assignee string) (domain.List, error) {
	list, err := domain.NewList(name, assignee, s.clock.Now())
	if err != nil {
		return domain.List{}, failed(ctx, s.log, "create list", err, "name", name)
	}
	if err := s.repo.Create(ctx, &list); err != nil {
		return domain.List{}, failed(ctx, s.log, "create list", err, "name", list.Name)
	}
	s.log.InfoContext(ctx, "list created", "list_id", list.ID, "name", list.Name, "assignee", list.Assignee)
	s.publish(ctx, domain.Event{Name: domain.EventListCreated, List: &list})
	return list, nil
}

func (s *Lists) Get(ctx context.Context, id int64) (domain.List, error) {
	list, err := s.repo.Get(ctx, id)
	if err != nil {
		return domain.List{}, failed(ctx, s.log, "get list", err, "list_id", id)
	}
	return list, nil
}

func (s *Lists) Find(ctx context.Context, ref string) (domain.List, error) {
	if domain.IsDigits(ref) {
		if id, err := strconv.ParseInt(ref, 10, 64); err == nil {
			return s.Get(ctx, id)
		}
	}
	list, err := s.repo.FindByName(ctx, ref)
	if err != nil {
		return domain.List{}, failed(ctx, s.log, "find list", err, "ref", ref)
	}
	return list, nil
}

func (s *Lists) All(ctx context.Context) ([]domain.List, error) {
	lists, err := s.repo.All(ctx)
	if err != nil {
		return nil, failed(ctx, s.log, "list lists", err)
	}
	s.log.DebugContext(ctx, "lists loaded", "count", len(lists))
	return lists, nil
}

func (s *Lists) Summaries(ctx context.Context) ([]domain.ListSummary, error) {
	summaries, err := s.repo.Summaries(ctx)
	if err != nil {
		return nil, failed(ctx, s.log, "summarize lists", err)
	}
	s.log.DebugContext(ctx, "list summaries loaded", "count", len(summaries))
	return summaries, nil
}

func (s *Lists) Update(ctx context.Context, id int64, patch domain.ListPatch) (domain.List, error) {
	list, err := s.repo.Get(ctx, id)
	if err != nil {
		return domain.List{}, failed(ctx, s.log, "update list", err, "list_id", id)
	}
	if err := list.Apply(patch, s.clock.Now()); err != nil {
		return domain.List{}, failed(ctx, s.log, "update list", err, "list_id", id)
	}
	if err := s.repo.Update(ctx, list); err != nil {
		return domain.List{}, failed(ctx, s.log, "update list", err, "list_id", id)
	}
	s.log.InfoContext(ctx, "list updated", "list_id", list.ID, "name", list.Name, "assignee", list.Assignee)
	s.publish(ctx, domain.Event{Name: domain.EventListUpdated, List: &list})
	return list, nil
}

func (s *Lists) SetArchived(ctx context.Context, id int64, archived bool) (domain.List, error) {
	list, err := s.repo.Get(ctx, id)
	if err != nil {
		return domain.List{}, failed(ctx, s.log, "archive list", err, "list_id", id)
	}
	if list.Archived == archived {
		return list, nil
	}
	list.SetArchived(archived, s.clock.Now())
	if err := s.repo.Update(ctx, list); err != nil {
		return domain.List{}, failed(ctx, s.log, "archive list", err, "list_id", id, "archived", archived)
	}
	event := domain.EventListUnarchived
	if archived {
		event = domain.EventListArchived
	}
	s.log.InfoContext(ctx, "list archive state changed", "list_id", list.ID, "name", list.Name, "archived", archived)
	s.publish(ctx, domain.Event{Name: event, List: &list})
	return list, nil
}

func (s *Lists) Delete(ctx context.Context, id int64) error {
	list, err := s.repo.Get(ctx, id)
	if err != nil {
		return failed(ctx, s.log, "delete list", err, "list_id", id)
	}
	if err := s.repo.Delete(ctx, id); err != nil {
		return failed(ctx, s.log, "delete list", err, "list_id", id)
	}
	s.log.InfoContext(ctx, "list deleted", "list_id", id, "name", list.Name)
	s.publish(ctx, domain.Event{Name: domain.EventListDeleted, List: &list})
	return nil
}
