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

const listColumns = "id, name, assignee, archived, created_at, updated_at"

type scanner interface {
	Scan(dest ...any) error
}

func scanList(row scanner) (domain.List, error) {
	var (
		l                        domain.List
		createdMicro, updatedMic int64
	)
	if err := row.Scan(&l.ID, &l.Name, &l.Assignee, &l.Archived, &createdMicro, &updatedMic); err != nil {
		return domain.List{}, err
	}
	l.CreatedAt, l.UpdatedAt = fromMicro(createdMicro), fromMicro(updatedMic)
	return l, nil
}

func toMicro(t time.Time) int64 { return t.UTC().UnixMicro() }

func fromMicro(v int64) time.Time { return time.UnixMicro(v).UTC() }

func (r *listRepo) Create(ctx context.Context, l *domain.List) error {
	res, err := r.db.ExecContext(ctx,
		"INSERT INTO lists (name, name_fold, assignee, archived, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)",
		l.Name, domain.FoldCase(l.Name), l.Assignee, l.Archived, toMicro(l.CreatedAt), toMicro(l.UpdatedAt))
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
SELECT l.id, l.name, l.assignee, l.archived, l.created_at, l.updated_at,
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
		var (
			s                        domain.ListSummary
			createdMicro, updatedMic int64
		)
		if err := rows.Scan(&s.ID, &s.Name, &s.Assignee, &s.Archived, &createdMicro, &updatedMic, &s.Open, &s.Active, &s.Closed); err != nil {
			return nil, err
		}
		s.CreatedAt, s.UpdatedAt = fromMicro(createdMicro), fromMicro(updatedMic)
		summaries = append(summaries, s)
	}
	return summaries, rows.Err()
}

func (r *listRepo) Update(ctx context.Context, l domain.List, readAt time.Time) error {
	res, err := r.db.ExecContext(ctx,
		"UPDATE lists SET name = ?, name_fold = ?, assignee = ?, archived = ?, updated_at = ? WHERE id = ? AND updated_at = ?",
		l.Name, domain.FoldCase(l.Name), l.Assignee, l.Archived, toMicro(l.UpdatedAt), l.ID, toMicro(readAt))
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
