package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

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
