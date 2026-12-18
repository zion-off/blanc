package sqlite

import (
	"context"
	"database/sql"
	"strconv"
	"strings"

	"github.com/zion-off/blanc/internal/domain"
)

type itemRepo struct {
	db *sql.DB
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

const itemColumns = "id, list_id, title, notes, status, assignee, rank, created_at, updated_at"

func scanItem(row scanner) (domain.Item, error) {
	var (
		it                       domain.Item
		createdMicro, updatedMic int64
	)
	err := row.Scan(&it.ID, &it.ListID, &it.Title, &it.Notes, &it.Status, &it.Assignee, &it.Rank, &createdMicro, &updatedMic)
	if err != nil {
		return domain.Item{}, err
	}
	it.CreatedAt, it.UpdatedAt = fromMicro(createdMicro), fromMicro(updatedMic)
	return it, nil
}

func (r *itemRepo) Create(ctx context.Context, it *domain.Item) error {
	res, err := r.db.ExecContext(ctx,
		"INSERT INTO items (list_id, title, notes, status, assignee, rank, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
		it.ListID, it.Title, it.Notes, it.Status, it.Assignee, it.Rank, toMicro(it.CreatedAt), toMicro(it.UpdatedAt))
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
	if f.Assignee != "" {
		query += " AND assignee = ? COLLATE NOCASE"
		args = append(args, f.Assignee)
	}
	if f.Text != "" {
		query += ` AND (title LIKE ? ESCAPE '\' OR notes LIKE ? ESCAPE '\')`
		pattern := "%" + likeEscaper.Replace(f.Text) + "%"
		args = append(args, pattern, pattern)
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
		items = append(items, it)
	}
	return items, rows.Err()
}

func (r *itemRepo) Update(ctx context.Context, it domain.Item) error {
	res, err := r.db.ExecContext(ctx,
		"UPDATE items SET list_id = ?, title = ?, notes = ?, status = ?, assignee = ?, rank = ?, updated_at = ? WHERE id = ?",
		it.ListID, it.Title, it.Notes, it.Status, it.Assignee, it.Rank, toMicro(it.UpdatedAt), it.ID)
	if err != nil {
		if isForeignKeyViolation(err) {
			return domain.Invalid("list %d or status %q does not exist", it.ListID, it.Status)
		}
		return err
	}
	return requireAffected(res, "item", strconv.FormatInt(it.ID, 10))
}

func (r *itemRepo) Delete(ctx context.Context, id int64) error {
	res, err := r.db.ExecContext(ctx, "DELETE FROM items WHERE id = ?", id)
	if err != nil {
		return err
	}
	return requireAffected(res, "item", strconv.FormatInt(id, 10))
}
