package app

import (
	"context"
	"errors"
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
	rec      Recorder
	log      *slog.Logger
}

func NewItems(items ItemRepository, lists listLookup, statuses statusLookup, rec Recorder, log *slog.Logger) *Items {
	return &Items{
		items:    items,
		lists:    lists,
		statuses: statuses,
		rec:      rec,
		log:      componentLogger(log, "items", rec),
	}
}

// Get returns the item with the id, or not_found.
func (s *Items) Get(ctx context.Context, id int64) (domain.Item, error) {
	item, err := s.readOne(ctx, id)
	if err != nil {
		return domain.Item{}, failed(ctx, s.log, "get item", err, "item_id", id)
	}
	return item, nil
}

func (s *Items) readOne(ctx context.Context, id int64) (domain.Item, error) {
	items, err := s.items.Get(ctx, []int64{id})
	if err != nil {
		return domain.Item{}, err
	}
	if len(items) == 0 {
		return domain.Item{}, notFound(id)
	}
	return items[0], nil
}

func notFound(id int64) error { return domain.NotFound("item", strconv.FormatInt(id, 10)) }

// GetMany returns the items with the ids, in the order of ids, with one
// read. If an id names no item it fails with not_found as a
// *domain.BatchError naming that id and its position.
func (s *Items) GetMany(ctx context.Context, ids []int64) ([]domain.Item, error) {
	items, err := s.read(ctx, ids)
	if err != nil {
		return nil, failed(ctx, s.log, "get items", err, "item_ids", ids)
	}
	return items, nil
}

func (s *Items) read(ctx context.Context, ids []int64) ([]domain.Item, error) {
	found, err := s.items.Get(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]domain.Item, len(found))
	for _, it := range found {
		byID[it.ID] = it
	}
	items := make([]domain.Item, len(ids))
	for i, id := range ids {
		it, ok := byID[id]
		if !ok {
			return nil, domain.InEntry(i, id, notFound(id))
		}
		items[i] = it
	}
	return items, nil
}

// ByLists returns the items of the lists in scope that match filter, one
// entry per list, with one read.
func (s *Items) ByLists(ctx context.Context, scope domain.ListScope, filter domain.ItemFilter) ([]domain.ListItems, error) {
	lists, err := s.items.ByLists(ctx, scope, filter)
	if err != nil {
		return nil, failed(ctx, s.log, "list items", err, "list_ids", scope.ListIDs, "all_lists", scope.AllLists)
	}
	s.log.DebugContext(ctx, "items loaded", "lists", len(lists))
	return lists, nil
}

// ByList returns the items of one list that match filter.
func (s *Items) ByList(ctx context.Context, listID int64, filter domain.ItemFilter) ([]domain.Item, error) {
	lists, err := s.ByLists(ctx, domain.ListsOf(listID), filter)
	if err != nil || len(lists) == 0 {
		return nil, err
	}
	return lists[0].Items, nil
}

// Add creates an item for every draft in the list listID, in order and
// next to each other, at a placement. A draft without a status gets todo.
func (s *Items) Add(ctx context.Context, listID int64, at domain.Placement, drafts []domain.ItemDraft) (domain.ItemsWritten, error) {
	if len(drafts) == 0 {
		return domain.ItemsWritten{}, nil
	}
	items := make([]domain.Item, len(drafts))
	batch := make([]pendingChange, len(drafts))
	for i, draft := range drafts {
		item, err := domain.NewItem(listID, draft, s.rec.Author(), s.rec.Now())
		if err != nil {
			return domain.ItemsWritten{}, failed(ctx, s.log, "add items", domain.InEntry(i, 0, err), "list_id", listID)
		}
		items[i] = item
		batch[i] = pendingChange{events: []domain.Event{itemEvent(domain.EventItemCreated, item)}, status: item.Status}
	}
	rec := s.rec.begin()
	if err := rec.checkBatch(ctx, batch); err != nil {
		return domain.ItemsWritten{}, failed(ctx, s.log, "add items", err, "list_id", listID)
	}
	written, err := s.items.Create(ctx, listID, at, items)
	if err != nil {
		return domain.ItemsWritten{}, failed(ctx, s.log, "add items", s.explain(ctx, err, batch), "list_id", listID)
	}
	for i, item := range written.Items {
		s.log.With(metaAttrs(domain.MetaPatch{Set: drafts[i].Meta})...).InfoContext(ctx, "item added", "item_id", item.ID, "list_id", listID, "status", item.Status, "rank", item.Rank)
		rec.publish(ctx, itemEvent(domain.EventItemCreated, item))
	}
	return written, nil
}

func itemEvent(name string, item domain.Item) domain.Event {
	return domain.Event{Name: name, Item: &item}
}

// explain words a write of batch that the store refused as invalid because
// an entry gives a status that does not exist as that status not being
// found. It looks statuses up in the catalog, which costs at most one read.
func (s *Items) explain(ctx context.Context, err error, batch []pendingChange) error {
	if !errors.Is(err, domain.ErrInvalid) {
		return err
	}
	first, last := 0, len(batch)
	var entry *domain.BatchError
	if errors.As(err, &entry) && entry.Index < len(batch) {
		first, last = entry.Index, entry.Index+1
	}
	for i, change := range batch[first:last] {
		if change.status == "" {
			continue
		}
		if _, lookup := s.statuses.Get(ctx, change.status); errors.Is(lookup, domain.ErrNotFound) {
			return domain.InEntry(first+i, change.id, lookup)
		}
	}
	return err
}

// write stores one update and returns the item as stored.
func (s *Items) write(ctx context.Context, update domain.ItemUpdate) (domain.Item, error) {
	written, err := s.items.Update(ctx, []domain.ItemUpdate{update})
	if err != nil {
		return domain.Item{}, err
	}
	return written.Items[0], nil
}

// Update applies a patch to every item the caller holds, in one write.
// Holding no items writes nothing.
func (s *Items) Update(ctx context.Context, held []domain.Item, patch domain.ItemPatch) (domain.ItemsWritten, error) {
	return s.modify(ctx, "update items", held, func(it *domain.Item) error {
		return it.Apply(patch, s.rec.Author(), s.rec.Now())
	}, metaAttrs(patch.Meta)...)
}

// Toggle marks the item done, or todo if its status is closed.
func (s *Items) Toggle(ctx context.Context, held domain.Item) (domain.ItemsWritten, error) {
	return s.modify(ctx, "toggle item", []domain.Item{held}, func(it *domain.Item) error {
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

func (s *Items) modify(ctx context.Context, op string, held []domain.Item, change func(*domain.Item) error, attrs ...any) (domain.ItemsWritten, error) {
	if len(held) == 0 {
		return domain.ItemsWritten{}, nil
	}
	ids := idsOf(held)
	rec := s.rec.begin()
	var before []domain.Item
	var written domain.ItemsWritten
	reread := func() ([]domain.Item, error) { return s.read(ctx, ids) }
	err := retryOnConflict(ctx, s.log, op, held, reread, func(current []domain.Item) error {
		next := make([]domain.Item, len(current))
		updates := make([]domain.ItemUpdate, len(current))
		batch := make([]pendingChange, len(current))
		for i, it := range current {
			next[i] = it
			if err := change(&next[i]); err != nil {
				return domain.InEntry(i, it.ID, err)
			}
			updates[i] = domain.ItemUpdate{Item: next[i], ReadAt: it.UpdatedAt}
			batch[i] = pendingChange{id: it.ID, events: updateEvents(it, next[i]), status: givenStatus(it, next[i])}
		}
		if err := rec.checkBatch(ctx, batch); err != nil {
			return err
		}
		stored, err := s.items.Update(ctx, updates)
		if err != nil {
			return s.explain(ctx, err, batch)
		}
		for i := range stored.Items {
			if err := s.confirmCreator(ctx, stored.Items[i], next[i]); err != nil {
				return domain.InEntry(i, next[i].ID, err)
			}
		}
		before, written = current, stored
		return nil
	}, "item_ids", ids)
	if err != nil {
		return domain.ItemsWritten{}, failed(ctx, s.log, op, err, "item_ids", ids)
	}
	for i, after := range written.Items {
		s.log.With(attrs...).With(creatorAttrs(before[i], after)...).InfoContext(ctx, "item updated", "item_id", after.ID, "list_id", after.ListID, "status_from", before[i].Status, "status_to", after.Status)
		rec.publish(ctx, updateEvents(before[i], after)...)
	}
	return written, nil
}

func idsOf(items []domain.Item) []int64 {
	ids := make([]int64, len(items))
	for i, it := range items {
		ids[i] = it.ID
	}
	return ids
}

// givenStatus is the status a change gives an item, or "" when the item
// keeps its status.
func givenStatus(before, after domain.Item) string {
	if after.Status == before.Status {
		return ""
	}
	return after.Status
}

func (s *Items) confirmCreator(ctx context.Context, stored, want domain.Item) error {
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
	err := retryOnConflict(ctx, s.log, op, struct{}{}, noReread, func(struct{}) error {
		current, err := s.readOne(ctx, id)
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
		next := current
		next.Place(target, s.rec.Author(), s.rec.Now())
		if err := rec.check(ctx, moveEvent(current, next)); err != nil {
			return err
		}
		after, err = s.write(ctx, domain.ItemUpdate{Item: next, ReadAt: current.UpdatedAt, Placement: &at})
		return err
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

func (s *Items) Delete(ctx context.Context, id int64) error {
	item, err := s.readOne(ctx, id)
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

// noReread lets a write that reads its record itself be retried on
// conflict.
func noReread() (struct{}, error) { return struct{}{}, nil }
