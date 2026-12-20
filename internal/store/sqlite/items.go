package sqlite

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

type itemRepo struct {
	db *sql.DB
	w  *writer
}

const itemColumns = "id, list_id, title, notes, status, assignee, rank, meta, created_by, updated_by, created_at, updated_at"

func scanItem(row scanner) (domain.Item, error) {
	var (
		it                         domain.Item
		meta, createdBy, updatedBy string
		createdMicro, updatedMicro int64
	)
	err := row.Scan(&it.ID, &it.ListID, &it.Title, &it.Notes, &it.Status, &it.Assignee, &it.Rank, &meta, &createdBy, &updatedBy, &createdMicro, &updatedMicro)
	if err != nil {
		return domain.Item{}, err
	}
	if it.Authorship, err = decodeAuthorship(meta, createdBy, updatedBy); err != nil {
		return domain.Item{}, err
	}
	it.CreatedAt, it.UpdatedAt = fromMicro(createdMicro), fromMicro(updatedMicro)
	return it, nil
}

func (r *itemRepo) Create(ctx context.Context, it *domain.Item) error {
	meta, err := encodeMeta(it.Meta)
	if err != nil {
		return err
	}
	res, err := r.db.ExecContext(ctx,
		"INSERT INTO items (list_id, title, notes, status, assignee, rank, meta, created_by, updated_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		it.ListID, it.Title, it.Notes, it.Status, it.Assignee, it.Rank, meta, it.CreatedBy.String(), it.UpdatedBy.String(), toMicro(it.CreatedAt), toMicro(it.UpdatedAt))
	if err != nil {
		if isForeignKeyViolation(err) {
			return domain.Invalid("list %d or status %q does not exist", it.ListID, it.Status)
		}
		return err
	}
	it.ID, err = res.LastInsertId()
	return err
}

func (r *itemRepo) Get(ctx context.Context, id int64) (domain.Item, error) {
	it, err := scanItem(r.db.QueryRowContext(ctx, "SELECT "+itemColumns+" FROM items WHERE id = ?", id))
	return it, notFoundIfNoRows(err, "item", strconv.FormatInt(id, 10))
}

func (r *itemRepo) ByList(ctx context.Context, listID int64, f domain.ItemFilter) ([]domain.Item, error) {
	query := "SELECT " + itemColumns + " FROM items WHERE list_id = ?"
	args := []any{listID}
	if len(f.Statuses) > 0 {
		query += " AND status IN (?" + strings.Repeat(", ?", len(f.Statuses)-1) + ")"
		for _, s := range f.Statuses {
			args = append(args, s)
		}
	}
	query += " ORDER BY rank, id"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []domain.Item
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		if f.Matches(it) {
			items = append(items, it)
		}
	}
	return items, rows.Err()
}

func (r *itemRepo) Update(ctx context.Context, it domain.Item, readAt time.Time) error {
	meta, err := encodeMeta(it.Meta)
	if err != nil {
		return err
	}
	res, err := r.db.ExecContext(ctx,
		"UPDATE items SET list_id = ?, title = ?, notes = ?, status = ?, assignee = ?, rank = ?, meta = ?, created_by = ?, updated_by = ?, updated_at = ? WHERE id = ? AND updated_at = ?",
		it.ListID, it.Title, it.Notes, it.Status, it.Assignee, it.Rank, meta, it.CreatedBy.String(), it.UpdatedBy.String(), toMicro(it.UpdatedAt), it.ID, toMicro(readAt))
	if err != nil {
		if isForeignKeyViolation(err) {
			return domain.Invalid("list %d or status %q does not exist", it.ListID, it.Status)
		}
		return err
	}
	return requireUnchanged(ctx, r.db, res, "items", "item", it.ID)
}

func (r *itemRepo) Delete(ctx context.Context, id int64) error {
	res, err := r.db.ExecContext(ctx, "DELETE FROM items WHERE id = ?", id)
	if err != nil {
		return err
	}
	return requireAffected(res, "item", strconv.FormatInt(id, 10))
}
