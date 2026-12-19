package sqlite

import (
	"context"
	"database/sql"
	"strconv"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

type listRepo struct {
	db *sql.DB
}

const listColumns = "id, name, assignee, archived, meta, created_by, updated_by, created_at, updated_at"

type scanner interface {
	Scan(dest ...any) error
}

type trailing struct {
	row   scanner
	extra []any
}

func (t trailing) Scan(dest ...any) error { return t.row.Scan(append(dest, t.extra...)...) }

func scanList(row scanner) (domain.List, error) {
	var (
		l                          domain.List
		meta, createdBy, updatedBy string
		createdMicro, updatedMicro int64
	)
	err := row.Scan(&l.ID, &l.Name, &l.Assignee, &l.Archived, &meta, &createdBy, &updatedBy, &createdMicro, &updatedMicro)
	if err != nil {
		return domain.List{}, err
	}
	if l.Authorship, err = decodeAuthorship(meta, createdBy, updatedBy); err != nil {
		return domain.List{}, err
	}
	l.CreatedAt, l.UpdatedAt = fromMicro(createdMicro), fromMicro(updatedMicro)
	return l, nil
}

func toMicro(t time.Time) int64 { return t.UTC().UnixMicro() }

func fromMicro(v int64) time.Time { return time.UnixMicro(v).UTC() }

func (r *listRepo) Create(ctx context.Context, l *domain.List) error {
	meta, err := encodeMeta(l.Meta)
	if err != nil {
		return err
	}
	res, err := r.db.ExecContext(ctx,
		"INSERT INTO lists (name, name_fold, assignee, archived, meta, created_by, updated_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		l.Name, domain.FoldCase(l.Name), l.Assignee, l.Archived, meta, l.CreatedBy.String(), l.UpdatedBy.String(), toMicro(l.CreatedAt), toMicro(l.UpdatedAt))
	if err != nil {
		if isUniqueViolation(err) {
			return domain.AlreadyExists("list", l.Name)
		}
		return err
	}
	l.ID, err = res.LastInsertId()
	return err
}

func (r *listRepo) Get(ctx context.Context, id int64) (domain.List, error) {
	l, err := scanList(r.db.QueryRowContext(ctx, "SELECT "+listColumns+" FROM lists WHERE id = ?", id))
	return l, notFoundIfNoRows(err, "list", strconv.FormatInt(id, 10))
}

func (r *listRepo) FindByName(ctx context.Context, name string) (domain.List, error) {
	l, err := scanList(r.db.QueryRowContext(ctx, "SELECT "+listColumns+" FROM lists WHERE name_fold = ?", domain.FoldCase(name)))
	return l, notFoundIfNoRows(err, "list", name)
}

func (r *listRepo) All(ctx context.Context) ([]domain.List, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+listColumns+" FROM lists ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lists []domain.List
	for rows.Next() {
		l, err := scanList(rows)
		if err != nil {
			return nil, err
		}
		lists = append(lists, l)
	}
	return lists, rows.Err()
}

const summariesQuery = `
SELECT l.id, l.name, l.assignee, l.archived, l.meta, l.created_by, l.updated_by, l.created_at, l.updated_at,
       COALESCE(SUM(s.category = 'open'), 0),
       COALESCE(SUM(s.category = 'active'), 0),
       COALESCE(SUM(s.category = 'closed'), 0)
FROM lists l
LEFT JOIN items i ON i.list_id = l.id
LEFT JOIN statuses s ON s.key = i.status
GROUP BY l.id
ORDER BY l.id`

func (r *listRepo) Summaries(ctx context.Context) ([]domain.ListSummary, error) {
	rows, err := r.db.QueryContext(ctx, summariesQuery)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var summaries []domain.ListSummary
	for rows.Next() {
		var s domain.ListSummary
		list, err := scanList(trailing{row: rows, extra: []any{&s.Open, &s.Active, &s.Closed}})
		if err != nil {
			return nil, err
		}
		s.List = list
		summaries = append(summaries, s)
	}
	return summaries, rows.Err()
}

func (r *listRepo) Update(ctx context.Context, l domain.List, readAt time.Time) error {
	meta, err := encodeMeta(l.Meta)
	if err != nil {
		return err
	}
	res, err := r.db.ExecContext(ctx,
		"UPDATE lists SET name = ?, name_fold = ?, assignee = ?, archived = ?, meta = ?, updated_by = ?, updated_at = ? WHERE id = ? AND updated_at = ?",
		l.Name, domain.FoldCase(l.Name), l.Assignee, l.Archived, meta, l.UpdatedBy.String(), toMicro(l.UpdatedAt), l.ID, toMicro(readAt))
	if err != nil {
		if isUniqueViolation(err) {
			return domain.AlreadyExists("list", l.Name)
		}
		return err
	}
	return requireUnchanged(ctx, r.db, res, "lists", "list", l.ID)
}

func (r *listRepo) Delete(ctx context.Context, id int64) error {
	res, err := r.db.ExecContext(ctx, "DELETE FROM lists WHERE id = ?", id)
	if err != nil {
		return err
	}
	return requireAffected(res, "list", strconv.FormatInt(id, 10))
}
