package app

import (
	"context"
	"errors"
	"log/slog"
	"strconv"

	"github.com/zion-off/blanc/internal/domain"
)

type Lists struct {
	repo ListRepository
	rec  Recorder
	log  *slog.Logger
}

func NewLists(repo ListRepository, rec Recorder, log *slog.Logger) *Lists {
	return &Lists{repo: repo, rec: rec, log: componentLogger(log, "lists", rec)}
}

func (s *Lists) Create(ctx context.Context, name, assignee string) (domain.List, error) {
	list, err := domain.NewList(name, assignee, s.rec.Author(), s.rec.Now())
	if err != nil {
		return domain.List{}, failed(ctx, s.log, "create list", err, "name", name)
	}
	if err := s.nameFree(ctx, list.Name, 0); err != nil {
		return domain.List{}, failed(ctx, s.log, "create list", err, "name", list.Name)
	}
	rec := s.rec.begin()
	if err := rec.check(ctx, listEvent(domain.EventListCreated, list)); err != nil {
		return domain.List{}, failed(ctx, s.log, "create list", err, "name", list.Name)
	}
	if err := s.repo.Create(ctx, &list); err != nil {
		return domain.List{}, failed(ctx, s.log, "create list", err, "name", list.Name)
	}
	s.log.InfoContext(ctx, "list created", "list_id", list.ID, "name", list.Name, "assignee", list.Assignee)
	rec.publish(ctx, listEvent(domain.EventListCreated, list))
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
	return s.modify(ctx, listEdit{op: "update list", done: "list updated", attrs: metaAttrs(patch.Meta)}, id, func(l *domain.List) (string, bool, error) {
		return domain.EventListUpdated, true, l.Apply(patch, s.rec.Author(), s.rec.Now())
	})
}

func (s *Lists) SetArchived(ctx context.Context, id int64, archived bool) (domain.List, error) {
	return s.modify(ctx, listEdit{op: "archive list", done: "list archive state changed", attrs: []any{"archived", archived}}, id, func(l *domain.List) (string, bool, error) {
		if l.Archived == archived {
			return "", false, nil
		}
		l.SetArchived(archived, s.rec.Author(), s.rec.Now())
		if archived {
			return domain.EventListArchived, true, nil
		}
		return domain.EventListUnarchived, true, nil
	})
}

type listEdit struct {
	op    string
	done  string
	attrs []any
}

func (s *Lists) modify(ctx context.Context, edit listEdit, id int64, change func(*domain.List) (event string, changed bool, err error)) (domain.List, error) {
	rec := s.rec.begin()
	var event string
	var changed bool
	var before, after domain.List
	err := retryOnConflict(ctx, s.log, edit.op, func() error {
		current, err := s.repo.Get(ctx, id)
		if err != nil {
			return err
		}
		next := current
		before, after = current, current
		if event, changed, err = change(&next); err != nil || !changed {
			return err
		}
		if next.Name != current.Name {
			if err := s.nameFree(ctx, next.Name, id); err != nil {
				return err
			}
		}
		if err := rec.check(ctx, listChange(event, current, next)); err != nil {
			return err
		}
		if err := s.repo.Update(ctx, next, current.UpdatedAt); err != nil {
			return err
		}
		after = next
		return nil
	}, "list_id", id)
	if err != nil {
		return domain.List{}, failed(ctx, s.log, edit.op, err, append([]any{"list_id", id}, edit.attrs...)...)
	}
	if !changed {
		return after, nil
	}
	s.log.With(edit.attrs...).InfoContext(ctx, edit.done, "list_id", after.ID, "name", after.Name, "assignee", after.Assignee)
	rec.publish(ctx, listChange(event, before, after))
	return after, nil
}

func (s *Lists) nameFree(ctx context.Context, name string, except int64) error {
	other, err := s.repo.FindByName(ctx, name)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return nil
	case err != nil:
		return err
	case other.ID != except:
		return domain.AlreadyExists("list", name)
	}
	return nil
}

func listEvent(name string, list domain.List) domain.Event {
	return domain.Event{Name: name, List: &list}
}

func listChange(name string, before, after domain.List) domain.Event {
	return domain.Event{Name: name, List: &after, PreviousList: &before}
}

func (s *Lists) Delete(ctx context.Context, id int64) error {
	list, err := s.repo.Get(ctx, id)
	if err != nil {
		return failed(ctx, s.log, "delete list", err, "list_id", id)
	}
	rec := s.rec.begin()
	deleted := listEvent(domain.EventListDeleted, list)
	if err := rec.check(ctx, deleted); err != nil {
		return failed(ctx, s.log, "delete list", err, "list_id", id)
	}
	if err := s.repo.Delete(ctx, id); err != nil {
		return failed(ctx, s.log, "delete list", err, "list_id", id)
	}
	s.log.InfoContext(ctx, "list deleted", "list_id", id, "name", list.Name)
	rec.publish(ctx, deleted)
	return nil
}
