package app

import (
	"context"
	"log/slog"
	"strconv"

	"github.com/zion-off/blanc/internal/domain"
)

type listLookup interface {
	Get(ctx context.Context, id int64) (domain.List, error)
}

type statusLookup interface {
	Get(ctx context.Context, key string) (domain.Status, error)
}

type Items struct {
	items    ItemRepository
	lists    listLookup
	statuses statusLookup
	ranks    rankAllocator
	locks    *listLocks
	rec      Recorder
	log      *slog.Logger
}

func NewItems(items ItemRepository, lists listLookup, statuses statusLookup, rec Recorder, log *slog.Logger) *Items {
	log = componentLogger(log, "items", rec)
	return &Items{
		items:    items,
		lists:    lists,
		statuses: statuses,
		ranks:    rankAllocator{items: items, clock: rec, log: log},
		locks:    &listLocks{},
		rec:      rec,
		log:      log,
	}
}

func (s *Items) Add(ctx context.Context, listID int64, draft domain.ItemDraft, at domain.Placement) (domain.Item, error) {
	if _, err := s.lists.Get(ctx, listID); err != nil {
		return domain.Item{}, failed(ctx, s.log, "add item", err, "list_id", listID)
	}
	draft, err := s.withKnownStatus(ctx, draft)
	if err != nil {
		return domain.Item{}, failed(ctx, s.log, "add item", err, "list_id", listID)
	}
	var item domain.Item
	err = retryOnConflict(ctx, s.log, "add item", func() error {
		unlock, err := s.locks.lock(ctx, listID)
		if err != nil {
			return err
		}
		defer unlock()
		key, _, err := s.ranks.allocate(ctx, listID, at, 0)
		if err != nil {
			return err
		}
		if item, err = domain.NewItem(listID, draft, key, s.rec.Author(), s.rec.Now()); err != nil {
			return err
		}
		return s.items.Create(ctx, &item)
	}, "list_id", listID)
	if err != nil {
		return domain.Item{}, failed(ctx, s.log, "add item", err, "list_id", listID)
	}
	s.log.With(metaAttrs(domain.MetaPatch{Set: draft.Meta})...).InfoContext(ctx, "item added", "item_id", item.ID, "list_id", listID, "status", item.Status, "rank", item.Rank)
	s.rec.Publish(ctx, domain.Event{Name: domain.EventItemCreated, Item: &item})
	return item, nil
}

func (s *Items) withKnownStatus(ctx context.Context, draft domain.ItemDraft) (domain.ItemDraft, error) {
	if draft.Status == "" {
		draft.Status = domain.StatusTodo
	}
	if _, err := s.statuses.Get(ctx, draft.Status); err != nil {
		return draft, err
	}
	return draft, nil
}

func (s *Items) Get(ctx context.Context, id int64) (domain.Item, error) {
	item, err := s.items.Get(ctx, id)
	if err != nil {
		return domain.Item{}, failed(ctx, s.log, "get item", err, "item_id", id)
	}
	return item, nil
}

func (s *Items) ByList(ctx context.Context, listID int64, filter domain.ItemFilter) ([]domain.Item, error) {
	items, err := s.items.ByList(ctx, listID, filter)
	if err != nil {
		return nil, failed(ctx, s.log, "list items", err, "list_id", listID)
	}
	s.log.DebugContext(ctx, "items loaded", "list_id", listID, "count", len(items))
	return items, nil
}

func (s *Items) Update(ctx context.Context, id int64, patch domain.ItemPatch) (domain.Item, error) {
	if patch.Status != nil {
		if _, err := s.statuses.Get(ctx, *patch.Status); err != nil {
			return domain.Item{}, failed(ctx, s.log, "update item", err, "item_id", id)
		}
	}
	before, item, err := s.modify(ctx, "update item", id, func(it *domain.Item) error {
		return it.Apply(patch, s.rec.Author(), s.rec.Now())
	})
	if err != nil {
		return domain.Item{}, failed(ctx, s.log, "update item", err, "item_id", id)
	}
	s.updated(ctx, before, item, metaAttrs(patch.Meta)...)
	return item, nil
}

func (s *Items) Toggle(ctx context.Context, id int64) (domain.Item, error) {
	before, item, err := s.modify(ctx, "toggle item", id, func(it *domain.Item) error {
		current, err := s.statuses.Get(ctx, it.Status)
		if err != nil {
			return err
		}
		next := domain.StatusDone
		if current.Closed() {
			next = domain.StatusTodo
		}
		return it.Apply(domain.ItemPatch{Status: &next}, s.rec.Author(), s.rec.Now())
	})
	if err != nil {
		return domain.Item{}, failed(ctx, s.log, "toggle item", err, "item_id", id)
	}
	s.updated(ctx, before, item)
	return item, nil
}

func (s *Items) modify(ctx context.Context, op string, id int64, change func(*domain.Item) error) (before, after domain.Item, err error) {
	err = retryOnConflict(ctx, s.log, op, func() error {
		current, err := s.items.Get(ctx, id)
		if err != nil {
			return err
		}
		next := current
		if err := change(&next); err != nil {
			return err
		}
		if err := s.items.Update(ctx, next, current.UpdatedAt); err != nil {
			return err
		}
		before, after = current, next
		return nil
	}, "item_id", id)
	return before, after, err
}

func (s *Items) updated(ctx context.Context, before, item domain.Item, attrs ...any) {
	s.log.With(attrs...).InfoContext(ctx, "item updated", "item_id", item.ID, "list_id", item.ListID, "status_from", before.Status, "status_to", item.Status)
	s.rec.Publish(ctx, domain.Event{Name: domain.EventItemUpdated, Item: &item, PreviousItem: &before, PreviousStatus: before.Status})
	if before.Status != item.Status {
		s.rec.Publish(ctx, domain.Event{Name: domain.EventItemStatusChanged, Item: &item, PreviousItem: &before, PreviousStatus: before.Status})
	}
}

func (s *Items) Move(ctx context.Context, id int64, at domain.Placement) (domain.Item, error) {
	return s.relocate(ctx, "move item", id, 0, at)
}

func (s *Items) MoveToList(ctx context.Context, id, listID int64, at domain.Placement) (domain.Item, error) {
	if _, err := s.lists.Get(ctx, listID); err != nil {
		return domain.Item{}, failed(ctx, s.log, "move item to list", err, "item_id", id, "list_id", listID)
	}
	return s.relocate(ctx, "move item to list", id, listID, at)
}

func (s *Items) relocate(ctx context.Context, op string, id, listID int64, at domain.Placement) (domain.Item, error) {
	var before, after domain.Item
	err := retryOnConflict(ctx, s.log, op, func() error {
		current, err := s.items.Get(ctx, id)
		if err != nil {
			return err
		}
		target := listID
		if target == 0 {
			target = current.ListID
		}
		before, after = current, current
		if target == current.ListID && at.AnchorID == id && (at.Kind == domain.PlacedBefore || at.Kind == domain.PlacedAfter) {
			return nil
		}
		unlock, err := s.locks.lock(ctx, target)
		if err != nil {
			return err
		}
		defer unlock()
		key, reranked, err := s.ranks.allocate(ctx, target, at, id)
		if err != nil {
			return err
		}
		if reranked {
			if current, err = s.reread(ctx, current); err != nil {
				return err
			}
		}
		next := current
		next.Place(target, key, s.rec.Author(), s.rec.Now())
		if err := s.items.Update(ctx, next, current.UpdatedAt); err != nil {
			return err
		}
		after = next
		return nil
	}, "item_id", id, "list_id", listID)
	if err != nil {
		return domain.Item{}, failed(ctx, s.log, op, err, "item_id", id, "list_id", listID)
	}
	switch {
	case after.UpdatedAt.Equal(before.UpdatedAt):
	case after.ListID != before.ListID:
		s.log.InfoContext(ctx, "item moved to another list", "item_id", id, "list_from", before.ListID, "list_to", after.ListID, "rank", after.Rank)
		s.rec.Publish(ctx, domain.Event{Name: domain.EventItemMoved, Item: &after, PreviousItem: &before, PreviousListID: before.ListID})
	default:
		s.log.InfoContext(ctx, "item moved", "item_id", id, "list_id", after.ListID, "rank_from", before.Rank, "rank_to", after.Rank, "placement", at.Kind, "anchor_id", at.AnchorID)
		s.rec.Publish(ctx, domain.Event{Name: domain.EventItemMoved, Item: &after, PreviousItem: &before})
	}
	return after, nil
}

func (s *Items) reread(ctx context.Context, item domain.Item) (domain.Item, error) {
	current, err := s.items.Get(ctx, item.ID)
	if err != nil {
		return domain.Item{}, err
	}
	if current.ListID != item.ListID {
		return domain.Item{}, domain.Conflict("item", strconv.FormatInt(item.ID, 10))
	}
	return current, nil
}

func (s *Items) Delete(ctx context.Context, id int64) error {
	item, err := s.items.Get(ctx, id)
	if err != nil {
		return failed(ctx, s.log, "delete item", err, "item_id", id)
	}
	if err := s.items.Delete(ctx, id); err != nil {
		return failed(ctx, s.log, "delete item", err, "item_id", id)
	}
	s.log.InfoContext(ctx, "item deleted", "item_id", id, "list_id", item.ListID)
	s.rec.Publish(ctx, domain.Event{Name: domain.EventItemDeleted, Item: &item})
	return nil
}
