package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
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

// joinedItemColumns are the columns of an item on the right of a LEFT JOIN
// with lists. A list with no matching items yields one row whose item id
// is 0.
const joinedItemColumns = "COALESCE(i.id, 0), COALESCE(i.list_id, 0), COALESCE(i.title, ''), COALESCE(i.notes, ''), " +
	"COALESCE(i.status, ''), COALESCE(i.assignee, ''), COALESCE(i.rank, ''), COALESCE(i.meta, '{}'), " +
	"COALESCE(i.created_by, 'user'), COALESCE(i.updated_by, 'user'), COALESCE(i.created_at, 0), COALESCE(i.updated_at, 0)"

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

// query runs a read whose ids, and statuses, are bound as one JSON value
// each. Those values have no size limit in the protocol, but SQLite has
// one, which query reports as invalid.
func (r *itemRepo) query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	return rows, explainTooBig(ctx, r.db, err)
}

// jsonIDs encodes ids as one JSON array, so a query takes any number of
// them as a single parameter through json_each.
func jsonIDs(ids []int64) string {
	raw, _ := json.Marshal(ids)
	return string(raw)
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

// itemsOfListsQuery reads the items of the lists named in a JSON array in
// the order of the index items_list_rank, so it needs no sort.
const itemsOfListsQuery = "SELECT " + itemColumns + " FROM items WHERE list_id IN (SELECT value FROM json_each(?))%s ORDER BY list_id, rank, id"

// allListsQuery reads every list with its items, one row with item id 0
// for a list with none, also in the order of the index.
const allListsQuery = `
SELECT l.id, ` + joinedItemColumns + `
FROM lists l
LEFT JOIN items i ON i.list_id = l.id%s
WHERE ? OR l.archived = 0
ORDER BY l.id, i.rank, i.id`

// ByLists reads the items of every list of the scope in one query. The
// status filter runs in SQL; the assignee and text filters, which need
// Unicode case folding, run here.
func (r *itemRepo) ByLists(ctx context.Context, scope domain.ListScope, f domain.ItemFilter) ([]domain.ListItems, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	if scope.AllLists {
		condition, args := statusFilter("i.status", f)
		return r.allLists(ctx, fmt.Sprintf(allListsQuery, condition), append(args, scope.IncludeArchived), f)
	}
	condition, args := statusFilter("status", f)
	return r.listsByID(ctx, scope.ListIDs, fmt.Sprintf(itemsOfListsQuery, condition), append([]any{jsonIDs(scope.ListIDs)}, args...), f)
}

// statusFilter is the SQL condition, and its argument, that keeps the
// items whose status column is one of the filter's statuses.
func statusFilter(column string, f domain.ItemFilter) (string, []any) {
	if len(f.Statuses) == 0 {
		return "", nil
	}
	statuses, _ := json.Marshal(f.Statuses)
	return " AND " + column + " IN (SELECT value FROM json_each(?))", []any{string(statuses)}
}

func (r *itemRepo) listsByID(ctx context.Context, ids []int64, query string, args []any, f domain.ItemFilter) ([]domain.ListItems, error) {
	rows, err := r.query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byList := map[int64][]domain.Item{}
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		if f.Matches(it) {
			byList[it.ListID] = append(byList[it.ListID], it)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	lists := make([]domain.ListItems, 0, len(ids))
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			lists = append(lists, domain.ListItems{ListID: id, Items: append([]domain.Item{}, byList[id]...)})
		}
	}
	return lists, nil
}

func (r *itemRepo) allLists(ctx context.Context, query string, args []any, f domain.ItemFilter) ([]domain.ListItems, error) {
	rows, err := r.query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	lists := []domain.ListItems{}
	for rows.Next() {
		var listID int64
		it, err := scanItem(leading{row: rows, first: []any{&listID}})
		if err != nil {
			return nil, err
		}
		if n := len(lists); n == 0 || lists[n-1].ListID != listID {
			lists = append(lists, domain.ListItems{ListID: listID, Items: []domain.Item{}})
		}
		if it.ID != 0 && f.Matches(it) {
			last := &lists[len(lists)-1]
			last.Items = append(last.Items, it)
		}
	}
	return lists, rows.Err()
}
