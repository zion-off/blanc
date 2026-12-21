package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

func (r *itemRepo) Create(ctx context.Context, listID int64, at domain.Placement, items []domain.Item) (domain.ItemsWritten, error) {
	if len(items) == 0 {
		return domain.ItemsWritten{}, domain.Invalid("items.create needs at least one item")
	}
	var out domain.ItemsWritten
	err := r.w.write(ctx, func(tx *sql.Tx) error {
		b := newItemBatch(tx)
		if err := b.requireList(ctx, listID); err != nil {
			return err
		}
		ranks, err := b.place(ctx, listID, at, 0, len(items), items[0].UpdatedAt)
		if err != nil {
			return err
		}
		ids := make([]int64, len(items))
		for i, it := range items {
			stored, err := b.insert(ctx, listID, ranks[i], it)
			if err != nil {
				return domain.InEntry(i, 0, err)
			}
			ids[i] = stored.ID
		}
		out = b.written(ids)
		return nil
	})
	return out, err
}

func (r *itemRepo) Update(ctx context.Context, updates []domain.ItemUpdate) (domain.ItemsWritten, error) {
	ids := make([]int64, len(updates))
	for i, u := range updates {
		ids[i] = u.Item.ID
	}
	if err := checkBatch("items.update", ids); err != nil {
		return domain.ItemsWritten{}, err
	}
	var out domain.ItemsWritten
	err := r.w.write(ctx, func(tx *sql.Tx) error {
		b := newItemBatch(tx)
		for i, u := range updates {
			if err := b.update(ctx, u); err != nil {
				return domain.InEntry(i, u.Item.ID, err)
			}
		}
		out = b.written(ids)
		return nil
	})
	return out, err
}

func (r *itemRepo) Delete(ctx context.Context, ids []int64) error {
	if err := checkBatch("items.delete", ids); err != nil {
		return err
	}
	return r.w.write(ctx, func(tx *sql.Tx) error {
		for i, id := range ids {
			res, err := tx.ExecContext(ctx, "DELETE FROM items WHERE id = ?", id)
			if err == nil {
				err = requireAffected(res, "item", strconv.FormatInt(id, 10))
			}
			if err != nil {
				return domain.InEntry(i, id, err)
			}
		}
		return nil
	})
}

// checkBatch rejects an empty batch, and an id named twice, reporting the
// second entry that names it.
func checkBatch(method string, ids []int64) error {
	if len(ids) == 0 {
		return domain.Invalid("%s needs at least one item", method)
	}
	seen := make(map[int64]bool, len(ids))
	for i, id := range ids {
		if seen[id] {
			return domain.InEntry(i, id, domain.Invalid("item %d appears more than once", id))
		}
		seen[id] = true
	}
	return nil
}

// itemBatch is a batch write of items in progress inside its transaction.
// It keeps the latest stored record of every item the batch wrote, so the
// result reports each one as it is when the batch commits, and the
// updated_at each respaced item had before the batch, which a later entry
// that names it is checked against.
type itemBatch struct {
	tx       *sql.Tx
	stored   map[int64]domain.Item
	respaced []int64
	before   map[int64]time.Time
}

func newItemBatch(tx *sql.Tx) *itemBatch {
	return &itemBatch{tx: tx, stored: map[int64]domain.Item{}, before: map[int64]time.Time{}}
}

func (b *itemBatch) requireList(ctx context.Context, id int64) error {
	var exists int
	err := b.tx.QueryRowContext(ctx, "SELECT 1 FROM lists WHERE id = ?", id).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Invalid("list %d does not exist", id)
	}
	return err
}

func (b *itemBatch) load(ctx context.Context, id int64) (domain.Item, error) {
	it, err := scanItem(b.tx.QueryRowContext(ctx, "SELECT "+itemColumns+" FROM items WHERE id = ?", id))
	return it, notFoundIfNoRows(err, "item", strconv.FormatInt(id, 10))
}

func (b *itemBatch) insert(ctx context.Context, listID int64, rank string, it domain.Item) (domain.Item, error) {
	meta, err := encodeMeta(it.Meta)
	if err != nil {
		return domain.Item{}, err
	}
	stored, err := scanItem(b.tx.QueryRowContext(ctx,
		"INSERT INTO items (list_id, title, notes, status, assignee, rank, meta, created_by, updated_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING "+itemColumns,
		listID, it.Title, it.Notes, it.Status, it.Assignee, rank, meta, it.CreatedBy.String(), it.UpdatedBy.String(), toMicro(it.CreatedAt), toMicro(it.UpdatedAt)))
	if err != nil {
		return domain.Item{}, b.explainWrite(ctx, err, it.Status)
	}
	b.keep(stored)
	return stored, nil
}

// update applies one entry of items.update: it checks the updated_at the
// caller read, places the item when it moves, and replaces its fields.
// Unlike a list, whose update checks updated_at in its WHERE clause, an
// item is loaded and checked here, because placing it needs its stored
// list and rank anyway.
func (b *itemBatch) update(ctx context.Context, u domain.ItemUpdate) error {
	current, err := b.load(ctx, u.Item.ID)
	if err != nil {
		return err
	}
	if toMicro(b.updatedBeforeBatch(current)) != toMicro(u.ReadAt) {
		return domain.Conflict("item", strconv.FormatInt(current.ID, 10))
	}
	target, rank := u.Item.ListID, current.Rank
	if target == 0 {
		target = current.ListID
	}
	if u.Placement != nil || target != current.ListID {
		if rank, err = b.move(ctx, current, target, u.Placement, u.Item.UpdatedAt); err != nil {
			return err
		}
	}
	it := u.Item
	it.UpdatedAt = b.stampAfterRespace(current, it.UpdatedAt)
	return b.replace(ctx, it, target, rank)
}

func (b *itemBatch) replace(ctx context.Context, it domain.Item, listID int64, rank string) error {
	meta, err := encodeMeta(it.Meta)
	if err != nil {
		return err
	}
	stored, err := scanItem(b.tx.QueryRowContext(ctx,
		"UPDATE items SET list_id = ?, title = ?, notes = ?, status = ?, assignee = ?, rank = ?, meta = ?, created_by = ?, updated_by = ?, updated_at = ? WHERE id = ? RETURNING "+itemColumns,
		listID, it.Title, it.Notes, it.Status, it.Assignee, rank, meta, it.CreatedBy.String(), it.UpdatedBy.String(), toMicro(it.UpdatedAt), it.ID))
	if err != nil {
		return b.explainWrite(ctx, err, it.Status)
	}
	b.keep(stored)
	return nil
}

// explainWrite turns a write of an item with the given status that broke a
// foreign key into invalid when the status does not exist. Any other
// failure, the list of the item included, which the batch checks before it
// writes, is returned as it is.
func (b *itemBatch) explainWrite(ctx context.Context, err error, status string) error {
	if !isForeignKeyViolation(err) {
		return err
	}
	var exists int
	switch lookup := b.tx.QueryRowContext(ctx, "SELECT 1 FROM statuses WHERE key = ?", status).Scan(&exists); {
	case errors.Is(lookup, sql.ErrNoRows):
		return domain.Invalid("status %q does not exist", status)
	case lookup != nil:
		return lookup
	}
	return err
}

// updatedBeforeBatch is the updated_at of it as it stood before the
// batch: an earlier entry that respaced it is not a concurrent change.
func (b *itemBatch) updatedBeforeBatch(it domain.Item) time.Time {
	if at, ok := b.before[it.ID]; ok {
		return at
	}
	return it.UpdatedAt
}

// stampAfterRespace is the updated_at an entry stores on the item current:
// stamp, or, when an earlier entry of the batch respaced the item to a
// time not before stamp, one microsecond after that time, so the
// updated_at of a record never goes back.
func (b *itemBatch) stampAfterRespace(current domain.Item, stamp time.Time) time.Time {
	if _, respaced := b.before[current.ID]; !respaced || toMicro(stamp) > toMicro(current.UpdatedAt) {
		return stamp
	}
	return current.UpdatedAt.Add(time.Microsecond)
}

// keep records the stored record of an item the batch wrote.
func (b *itemBatch) keep(it domain.Item) {
	b.stored[it.ID] = it
}

func (b *itemBatch) written(ids []int64) domain.ItemsWritten {
	return domain.ItemsWritten{Items: b.records(ids), Respaced: b.records(b.respaced)}
}

func (b *itemBatch) records(ids []int64) []domain.Item {
	items := make([]domain.Item, len(ids))
	for i, id := range ids {
		items[i] = b.stored[id]
	}
	return items
}
