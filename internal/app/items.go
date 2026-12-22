package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"

	"github.com/zion-off/blanc/internal/domain"
)

type statusLookup interface {
	Get(ctx context.Context, key string) (domain.Status, error)
}

// Items reads and writes items. Every write takes the records the caller
// holds, sends one batch to the store, all or nothing, and returns the
// records as stored. It reads the records again only when the store reports
// that one changed since the caller read it, and then writes once more.
type Items struct {
	items    ItemRepository
	statuses statusLookup
	rec      Recorder
	log      *slog.Logger
}

func NewItems(items ItemRepository, statuses statusLookup, rec Recorder, log *slog.Logger) *Items {
	return &Items{
		items:    items,
		statuses: statuses,
		rec:      rec,
		log:      componentLogger(log, "items", rec),
	}
}

// Get returns the item with the id, or not_found.
func (s *Items) Get(ctx context.Context, id int64) (domain.Item, error) {
	items, err := s.read(ctx, []int64{id})
	if err != nil {
		return domain.Item{}, failed(ctx, s.log, "get item", entryCause(err), "item_id", id)
	}
	return items[0], nil
}

// entryCause is why the entry a *domain.BatchError names failed, or err
// itself when it names no entry.
func entryCause(err error) error {
	var entry *domain.BatchError
	if errors.As(err, &entry) {
		return entry.Err
	}
	return err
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
	items := make([]domain.ItemInput, len(drafts))
	batch := make([]pendingChange, len(drafts))
	for i, draft := range drafts {
		item, err := domain.NewItem(listID, draft, s.rec.ResolveAuthor(ctx), s.rec.Now())
		if err != nil {
			return domain.ItemsWritten{}, failed(ctx, s.log, "add items", domain.InEntry(i, 0, err), "list_id", listID)
		}
		items[i] = item.Input()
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
	changes := make([][]domain.Event, len(written.Items))
	for i, item := range written.Items {
		s.log.With(metaAttrs(domain.MetaPatch{Set: drafts[i].Meta})...).InfoContext(ctx, "item added", "item_id", item.ID, "list_id", listID, "status", item.Status, "rank", item.Rank)
		changes[i] = []domain.Event{itemEvent(domain.EventItemCreated, item)}
	}
	rec.publishBatch(ctx, changes)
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

// Update applies a patch to every item the caller holds, in one write.
// Holding no items writes nothing.
func (s *Items) Update(ctx context.Context, held []domain.Item, patch domain.ItemPatch) (domain.ItemsWritten, error) {
	return s.modify(ctx, held, itemWrite{
		op: "update items",
		change: func(it *domain.Item) error {
			return it.Apply(patch, s.rec.ResolveAuthor(ctx), s.rec.Now())
		},
		events: updateEvents,
		logged: s.loggedUpdate(metaAttrs(patch.Meta)...),
	})
}

// Toggle marks the item done, or todo if its status is closed.
func (s *Items) Toggle(ctx context.Context, held domain.Item) (domain.ItemsWritten, error) {
	return s.modify(ctx, []domain.Item{held}, itemWrite{
		op: "toggle item",
		change: func(it *domain.Item) error {
			current, err := s.statuses.Get(ctx, it.Status)
			if err != nil {
				return err
			}
			next := domain.StatusDone
			if current.Closed() {
				next = domain.StatusTodo
			}
			return it.Apply(domain.ItemPatch{Status: &next}, s.rec.ResolveAuthor(ctx), s.rec.Now())
		},
		events: updateEvents,
		logged: s.loggedUpdate(),
	})
}

// Move moves the item the caller holds within its list. Placing an item
// next to itself changes nothing and writes nothing.
func (s *Items) Move(ctx context.Context, held domain.Item, at domain.Placement) (domain.ItemsWritten, error) {
	return s.relocate(ctx, "move item", held, held.ListID, at)
}

// MoveToList moves the item the caller holds to the list listID, at a
// placement in that list.
func (s *Items) MoveToList(ctx context.Context, held domain.Item, listID int64, at domain.Placement) (domain.ItemsWritten, error) {
	return s.relocate(ctx, "move item to list", held, listID, at)
}

func (s *Items) relocate(ctx context.Context, op string, held domain.Item, listID int64, at domain.Placement) (domain.ItemsWritten, error) {
	if listID == held.ListID && at.AnchorID == held.ID && (at.Kind == domain.PlacedBefore || at.Kind == domain.PlacedAfter) {
		return domain.ItemsWritten{Items: []domain.Item{held}}, nil
	}
	return s.modify(ctx, []domain.Item{held}, itemWrite{
		op: op,
		change: func(it *domain.Item) error {
			it.MoveTo(listID, s.rec.ResolveAuthor(ctx), s.rec.Now())
			return nil
		},
		placement: &at,
		events: func(before, after domain.Item) []domain.Event {
			return []domain.Event{moveEvent(before, after)}
		},
		logged: s.loggedMove(at),
	})
}

// itemWrite is one kind of change to the items a caller holds: what it does
// to each item, where it places them, and the events and the log line of
// each change once it is written.
type itemWrite struct {
	op        string
	change    func(*domain.Item) error
	placement *domain.Placement
	events    func(before, after domain.Item) []domain.Event
	logged    func(ctx context.Context, before, after domain.Item)
}

// plan applies the change to every item as currently read, and returns the
// updates to send and the changes to check.
func (w itemWrite) plan(current []domain.Item) ([]domain.ItemUpdate, []pendingChange, error) {
	updates := make([]domain.ItemUpdate, len(current))
	batch := make([]pendingChange, len(current))
	for i, it := range current {
		next := it
		if err := w.change(&next); err != nil {
			return nil, nil, domain.InEntry(i, it.ID, err)
		}
		updates[i] = domain.ItemUpdate{Item: next, ReadAt: it.UpdatedAt, Placement: w.placement}
		batch[i] = pendingChange{id: it.ID, events: w.events(it, next), status: givenStatus(it, next)}
	}
	return updates, batch, nil
}

// modify writes the change w to every item the caller holds, in one batch,
// after the checks accept it. Holding no items writes nothing.
func (s *Items) modify(ctx context.Context, held []domain.Item, w itemWrite) (domain.ItemsWritten, error) {
	if len(held) == 0 {
		return domain.ItemsWritten{}, nil
	}
	ids := idsOf(held)
	rec := s.rec.begin()
	var before []domain.Item
	var written domain.ItemsWritten
	reread := func() ([]domain.Item, error) { return s.read(ctx, ids) }
	err := retryOnConflict(ctx, s.log, w.op, held, reread, func(current []domain.Item) error {
		updates, batch, err := w.plan(current)
		if err != nil {
			return err
		}
		if err := rec.checkBatch(ctx, batch); err != nil {
			return err
		}
		stored, err := s.items.Update(ctx, updates)
		if err != nil {
			return s.explain(ctx, err, batch)
		}
		for i := range stored.Items {
			if err := s.confirmCreator(ctx, stored.Items[i], updates[i].Item); err != nil {
				return domain.InEntry(i, updates[i].Item.ID, err)
			}
		}
		before, written = current, stored
		return nil
	}, "item_ids", ids)
	if err != nil {
		return domain.ItemsWritten{}, failed(ctx, s.log, w.op, err, "item_ids", ids)
	}
	changes := make([][]domain.Event, len(written.Items))
	for i, after := range written.Items {
		w.logged(ctx, before[i], after)
		changes[i] = w.events(before[i], after)
	}
	rec.publishBatch(ctx, changes)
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

func (s *Items) loggedUpdate(attrs ...any) func(context.Context, domain.Item, domain.Item) {
	return func(ctx context.Context, before, after domain.Item) {
		s.log.With(attrs...).With(creatorAttrs(before, after)...).InfoContext(ctx, "item updated", "item_id", after.ID, "list_id", after.ListID, "status_from", before.Status, "status_to", after.Status)
	}
}

func (s *Items) loggedMove(at domain.Placement) func(context.Context, domain.Item, domain.Item) {
	return func(ctx context.Context, before, after domain.Item) {
		if after.ListID != before.ListID {
			s.log.InfoContext(ctx, "item moved to another list", "item_id", after.ID, "list_from", before.ListID, "list_to", after.ListID, "rank", after.Rank)
			return
		}
		s.log.InfoContext(ctx, "item moved", "item_id", after.ID, "list_id", after.ListID, "rank_from", before.Rank, "rank_to", after.Rank, "placement", at.Kind, "anchor_id", at.AnchorID)
	}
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

func moveEvent(before, after domain.Item) domain.Event {
	e := domain.Event{Name: domain.EventItemMoved, Item: &after, PreviousItem: &before}
	if after.ListID != before.ListID {
		e.PreviousListID = before.ListID
	}
	return e
}

// Delete deletes the items the caller holds, in one write.
func (s *Items) Delete(ctx context.Context, held []domain.Item) error {
	if len(held) == 0 {
		return nil
	}
	ids := idsOf(held)
	batch := make([]pendingChange, len(held))
	for i, it := range held {
		batch[i] = pendingChange{id: it.ID, events: []domain.Event{itemEvent(domain.EventItemDeleted, it)}}
	}
	rec := s.rec.begin()
	if err := rec.checkBatch(ctx, batch); err != nil {
		return failed(ctx, s.log, "delete items", err, "item_ids", ids)
	}
	if err := s.items.Delete(ctx, ids); err != nil {
		return failed(ctx, s.log, "delete items", err, "item_ids", ids)
	}
	for _, it := range held {
		s.log.InfoContext(ctx, "item deleted", "item_id", it.ID, "list_id", it.ListID)
	}
	rec.publishBatch(ctx, eventsOf(batch))
	return nil
}
