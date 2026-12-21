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

// Update applies a patch to the list the caller holds and returns the list
// as stored. It reads the list again only if it changed since the caller
// read it.
func (s *Lists) Update(ctx context.Context, held domain.List, patch domain.ListPatch) (domain.List, error) {
	return s.modify(ctx, listEdit{op: "update list", done: "list updated", attrs: metaAttrs(patch.Meta)}, held, func(l *domain.List) (string, bool, error) {
		return domain.EventListUpdated, true, l.Apply(patch, s.rec.Author(), s.rec.Now())
	})
}

// SetArchived archives or unarchives the list the caller holds and returns
// the list as stored. A list already in that state is returned unchanged,
// without a write.
func (s *Lists) SetArchived(ctx context.Context, held domain.List, archived bool) (domain.List, error) {
	return s.modify(ctx, listEdit{op: "archive list", done: "list archive state changed", attrs: []any{"archived", archived}}, held, func(l *domain.List) (string, bool, error) {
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

func (s *Lists) modify(ctx context.Context, edit listEdit, held domain.List, change func(*domain.List) (event string, changed bool, err error)) (domain.List, error) {
	rec := s.rec.begin()
	var event string
	var changed bool
	var before, after domain.List
	reread := func() (domain.List, error) { return s.repo.Get(ctx, held.ID) }
	err := retryOnConflict(ctx, s.log, edit.op, held, reread, func(current domain.List) error {
		next := current
		before, after = current, current
		var err error
		if event, changed, err = change(&next); err != nil || !changed {
			return err
		}
		if next.Name != current.Name {
			if err := s.nameFree(ctx, next.Name, current.ID); err != nil {
				return err
			}
		}
		if err := rec.check(ctx, listChange(event, current, next)); err != nil {
			return err
		}
		after, err = s.repo.Update(ctx, next, current.UpdatedAt)
		return err
	}, "list_id", held.ID)
	if err != nil {
		return domain.List{}, failed(ctx, s.log, edit.op, err, append([]any{"list_id", held.ID}, edit.attrs...)...)
	}
	if !changed {
		return after, nil
	}
	s.log.With(edit.attrs...).InfoContext(ctx, edit.done, "list_id", after.ID, "name", after.Name, "assignee", after.Assignee)
	rec.publish(ctx, listChange(event, before, after))
	return after, nil
}

func listEvent(name string, list domain.List) domain.Event {
	return domain.Event{Name: name, List: &list}
}

func listChange(name string, before, after domain.List) domain.Event {
	return domain.Event{Name: name, List: &after, PreviousList: &before}
}

// Delete deletes the list the caller holds, with its items.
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

func (s *Lists) Delete(ctx context.Context, held domain.List) error {
	rec := s.rec.begin()
	deleted := listEvent(domain.EventListDeleted, held)
	if err := rec.check(ctx, deleted); err != nil {
		return failed(ctx, s.log, "delete list", err, "list_id", held.ID)
	}
	if err := s.repo.Delete(ctx, held.ID); err != nil {
		return failed(ctx, s.log, "delete list", err, "list_id", held.ID)
	}
	s.log.InfoContext(ctx, "list deleted", "list_id", held.ID, "name", held.Name)
	rec.publish(ctx, deleted)
	return nil
}
