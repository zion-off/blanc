package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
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

func (r *itemRepo) Get(ctx context.Context, ids []int64) ([]domain.Item, error) {
	if len(ids) == 0 {
		return nil, domain.Invalid("items.get needs at least one id")
	}
	rows, err := r.query(ctx, "SELECT "+itemColumns+" FROM items WHERE id IN (SELECT value FROM json_each(?))", jsonIDs(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[int64]domain.Item{}
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		found[it.ID] = it
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	items := make([]domain.Item, 0, len(found))
	for _, id := range ids {
		if it, ok := found[id]; ok {
			items = append(items, it)
			delete(found, id)
		}
	}
	return items, nil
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
