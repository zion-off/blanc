package app

import (
	"context"
	"fmt"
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
	item, err := domain.NewItem(listID, draft, "", s.rec.Author(), s.rec.Now())
	if err != nil {
		return domain.Item{}, failed(ctx, s.log, "add item", err, "list_id", listID)
	}
	rec := s.rec.begin()
	if err := rec.check(ctx, itemEvent(domain.EventItemCreated, item)); err != nil {
		return domain.Item{}, failed(ctx, s.log, "add item", err, "list_id", listID)
	}
	err = retryOnConflict(ctx, s.log, "add item", func() error {
		unlock, err := s.locks.lock(ctx, listID)
		if err != nil {
			return err
		}
		defer unlock()
		if _, _, err = s.ranks.allocate(ctx, listID, at, 0); err != nil {
			return err
		}
		written, err := s.items.Create(ctx, listID, at, []domain.Item{item})
		if err != nil {
			return err
		}
		item = written.Items[0]
		return nil
	}, "list_id", listID)
	if err != nil {
		return domain.Item{}, failed(ctx, s.log, "add item", err, "list_id", listID)
	}
	s.log.With(metaAttrs(domain.MetaPatch{Set: draft.Meta})...).InfoContext(ctx, "item added", "item_id", item.ID, "list_id", listID, "status", item.Status, "rank", item.Rank)
	rec.publish(ctx, itemEvent(domain.EventItemCreated, item))
	return item, nil
}

func itemEvent(name string, item domain.Item) domain.Event {
	return domain.Event{Name: name, Item: &item}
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
	item, err := s.read(ctx, id)
	if err != nil {
		return domain.Item{}, failed(ctx, s.log, "get item", err, "item_id", id)
	}
	return item, nil
}

// read returns the item with the given id, or not_found.
func (s *Items) read(ctx context.Context, id int64) (domain.Item, error) {
	items, err := s.items.Get(ctx, []int64{id})
	if err != nil {
		return domain.Item{}, err
	}
	if len(items) == 0 {
		return domain.Item{}, domain.NotFound("item", strconv.FormatInt(id, 10))
	}
	return items[0], nil
}

func (s *Items) ByList(ctx context.Context, listID int64, filter domain.ItemFilter) ([]domain.Item, error) {
	lists, err := s.items.ByLists(ctx, domain.ListsOf(listID), filter)
	if err != nil {
		return nil, failed(ctx, s.log, "list items", err, "list_id", listID)
	}
	items := lists[0].Items
	s.log.DebugContext(ctx, "items loaded", "list_id", listID, "count", len(items))
	return items, nil
}

func (s *Items) Update(ctx context.Context, id int64, patch domain.ItemPatch) (domain.Item, error) {
	if patch.Status != nil {
		if _, err := s.statuses.Get(ctx, *patch.Status); err != nil {
			return domain.Item{}, failed(ctx, s.log, "update item", err, "item_id", id)
		}
	}
	return s.modify(ctx, "update item", id, func(it *domain.Item) error {
		return it.Apply(patch, s.rec.Author(), s.rec.Now())
	}, metaAttrs(patch.Meta)...)
}

func (s *Items) Toggle(ctx context.Context, id int64) (domain.Item, error) {
	return s.modify(ctx, "toggle item", id, func(it *domain.Item) error {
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
}

func (s *Items) modify(ctx context.Context, op string, id int64, change func(*domain.Item) error, attrs ...any) (domain.Item, error) {
	rec := s.rec.begin()
	var before, after domain.Item
	err := retryOnConflict(ctx, s.log, op, func() error {
		current, err := s.read(ctx, id)
		if err != nil {
			return err
		}
		next := current
		if err := change(&next); err != nil {
			return err
		}
		if err := rec.check(ctx, updateEvents(current, next)...); err != nil {
			return err
		}
		if err := s.items.Update(ctx, next, current.UpdatedAt); err != nil {
			return err
		}
		if current.CreatedBy != next.CreatedBy {
			if err := s.confirmCreator(ctx, next); err != nil {
				return err
			}
		}
		before, after = current, next
		return nil
	}, "item_id", id)
	if err != nil {
		return domain.Item{}, failed(ctx, s.log, op, err, "item_id", id)
	}
	s.log.With(attrs...).With(creatorAttrs(before, after)...).InfoContext(ctx, "item updated", "item_id", after.ID, "list_id", after.ListID, "status_from", before.Status, "status_to", after.Status)
	rec.publish(ctx, updateEvents(before, after)...)
	return after, nil
}

func (s *Items) confirmCreator(ctx context.Context, want domain.Item) error {
	stored, err := s.read(ctx, want.ID)
	if err != nil {
		return err
	}
	if stored.CreatedBy != want.CreatedBy {
		s.log.ErrorContext(ctx, "store ignored the change of created_by", "item_id", want.ID, "created_by_stored", stored.CreatedBy.String(), "created_by_wanted", want.CreatedBy.String())
		return fmt.Errorf("the store kept created_by %q instead of saving %q; it does not support changing the creator of an item", stored.CreatedBy, want.CreatedBy)
	}
	return nil
}

func creatorAttrs(before, after domain.Item) []any {
	if before.CreatedBy == after.CreatedBy {
		return nil
	}
	return []any{"created_by_from", before.CreatedBy.String(), "created_by_to", after.CreatedBy.String()}
}

func updateEvents(before, after domain.Item) []domain.Event {
	events := []domain.Event{{Name: domain.EventItemUpdated, Item: &after, PreviousItem: &before, PreviousStatus: before.Status}}
	if before.Status != after.Status {
		events = append(events, domain.Event{Name: domain.EventItemStatusChanged, Item: &after, PreviousItem: &before, PreviousStatus: before.Status})
	}
	return events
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
	rec := s.rec.begin()
	var before, after domain.Item
	err := retryOnConflict(ctx, s.log, op, func() error {
		current, err := s.read(ctx, id)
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
		proposed := current
		proposed.Place(target, "", s.rec.Author(), s.rec.Now())
		if err := rec.check(ctx, moveEvent(current, proposed)); err != nil {
			return err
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
		return after, nil
	case after.ListID != before.ListID:
		s.log.InfoContext(ctx, "item moved to another list", "item_id", id, "list_from", before.ListID, "list_to", after.ListID, "rank", after.Rank)
	default:
		s.log.InfoContext(ctx, "item moved", "item_id", id, "list_id", after.ListID, "rank_from", before.Rank, "rank_to", after.Rank, "placement", at.Kind, "anchor_id", at.AnchorID)
	}
	rec.publish(ctx, moveEvent(before, after))
	return after, nil
}

func moveEvent(before, after domain.Item) domain.Event {
	e := domain.Event{Name: domain.EventItemMoved, Item: &after, PreviousItem: &before}
	if after.ListID != before.ListID {
		e.PreviousListID = before.ListID
	}
	return e
}

func (s *Items) reread(ctx context.Context, item domain.Item) (domain.Item, error) {
	current, err := s.read(ctx, item.ID)
	if err != nil {
		return domain.Item{}, err
	}
	if current.ListID != item.ListID {
		return domain.Item{}, domain.Conflict("item", strconv.FormatInt(item.ID, 10))
	}
	return current, nil
}

func (s *Items) Delete(ctx context.Context, id int64) error {
	item, err := s.read(ctx, id)
	if err != nil {
		return failed(ctx, s.log, "delete item", err, "item_id", id)
	}
	rec := s.rec.begin()
	deleted := itemEvent(domain.EventItemDeleted, item)
	if err := rec.check(ctx, deleted); err != nil {
		return failed(ctx, s.log, "delete item", err, "item_id", id)
	}
	if err := s.items.Delete(ctx, []int64{id}); err != nil {
		return failed(ctx, s.log, "delete item", err, "item_id", id)
	}
	s.log.InfoContext(ctx, "item deleted", "item_id", id, "list_id", item.ListID)
	rec.publish(ctx, deleted)
	return nil
}
