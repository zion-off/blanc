package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

type listRepo struct {
	db *sql.DB
	w  *writer
}

const listColumns = "id, name, assignee, archived, auto_archive, auto_delete, meta, created_by, updated_by, created_at, updated_at, archived_at, activity_at"

// stampList sets the columns every change to a list stamps, from the named
// parameters archived, updated_by and updated_at. It keeps archived_at and
// activity_at as the store protocol says: archived_at is the time the list
// was archived, and activity_at never goes backwards.
const stampList = `archived = :archived, updated_by = :updated_by, updated_at = :updated_at,
	archived_at = CASE WHEN NOT :archived THEN NULL WHEN archived THEN archived_at ELSE :updated_at END,
	activity_at = MAX(activity_at, :updated_at)`

type scanner interface {
	Scan(dest ...any) error
}

// querier runs a query on the database or inside a transaction.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

type trailing struct {
	row   scanner
	extra []any
}

func (t trailing) Scan(dest ...any) error { return t.row.Scan(append(dest, t.extra...)...) }

type leading struct {
	row   scanner
	first []any
}

func (l leading) Scan(dest ...any) error { return l.row.Scan(slices.Concat(l.first, dest)...) }

func scanList(row scanner) (domain.List, error) {
	var (
		l                                         domain.List
		meta, createdBy, updatedBy                string
		createdMicro, updatedMicro, activityMicro int64
		archivedMicro                             *int64
	)
	err := row.Scan(&l.ID, &l.Name, &l.Assignee, &l.Archived, &l.AutoArchive, &l.AutoDelete, &meta, &createdBy, &updatedBy,
		&createdMicro, &updatedMicro, &archivedMicro, &activityMicro)
	if err != nil {
		return domain.List{}, err
	}
	if l.Authorship, err = decodeAuthorship(meta, createdBy, updatedBy); err != nil {
		return domain.List{}, err
	}
	l.CreatedAt, l.UpdatedAt, l.ActivityAt = fromMicro(createdMicro), fromMicro(updatedMicro), fromMicro(activityMicro)
	l.ArchivedAt = fromOptionalMicro(archivedMicro)
	return l, nil
}

func toMicro(t time.Time) int64 { return t.UTC().UnixMicro() }

func fromMicro(v int64) time.Time { return time.UnixMicro(v).UTC() }

// fromOptionalMicro reads a time column that may be NULL, which is the
// zero time.
func fromOptionalMicro(v *int64) time.Time {
	if v == nil {
		return time.Time{}
	}
	return fromMicro(*v)
}

func (r *listRepo) Create(ctx context.Context, l *domain.List) error {
	meta, err := encodeMeta(l.Meta)
	if err != nil {
		return err
	}
	var stored domain.List
	err = r.w.write(ctx, func(tx *sql.Tx) error {
		var err error
		stored, err = scanList(tx.QueryRowContext(ctx, `INSERT INTO lists
	(name, name_fold, assignee, archived, auto_archive, auto_delete, meta, created_by, updated_by, created_at, updated_at, archived_at, activity_at)
VALUES (:name, :name_fold, :assignee, :archived, :auto_archive, :auto_delete, :meta, :created_by, :updated_by, :created_at, :updated_at,
	CASE WHEN :archived THEN :updated_at END, :created_at)
RETURNING `+listColumns,
			sql.Named("name", l.Name), sql.Named("name_fold", domain.FoldCase(l.Name)), sql.Named("assignee", l.Assignee),
			sql.Named("archived", l.Archived), sql.Named("auto_archive", l.AutoArchive), sql.Named("auto_delete", l.AutoDelete),
			sql.Named("meta", meta), sql.Named("created_by", l.CreatedBy.String()), sql.Named("updated_by", l.UpdatedBy.String()),
			sql.Named("created_at", toMicro(l.CreatedAt)), sql.Named("updated_at", toMicro(l.UpdatedAt))))
		if isUniqueViolation(err) {
			return domain.AlreadyExists("list", l.Name)
		}
		return err
	})
	if err != nil {
		return err
	}
	*l = stored
	return nil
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
	return queryLists(ctx, r.db, "SELECT "+listColumns+" FROM lists ORDER BY id")
}

// queryLists runs a statement that returns listColumns and scans each row.
func queryLists(ctx context.Context, q querier, query string, args ...any) ([]domain.List, error) {
	rows, err := q.QueryContext(ctx, query, args...)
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

// summariesQuery reads each list with its item counts by status category.
// The counts come from a subquery whose columns share no name with a
// list's, so the list columns are listColumns unqualified.
const summariesQuery = `
SELECT ` + listColumns + `, COALESCE(c.n_open, 0), COALESCE(c.n_active, 0), COALESCE(c.n_closed, 0)
FROM lists
LEFT JOIN (
	SELECT i.list_id,
	       SUM(s.category = 'open') AS n_open,
	       SUM(s.category = 'active') AS n_active,
	       SUM(s.category = 'closed') AS n_closed
	FROM items i
	JOIN statuses s ON s.key = i.status
	GROUP BY i.list_id
) c ON c.list_id = lists.id
ORDER BY lists.id`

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

func (r *listRepo) Update(ctx context.Context, l domain.List, readAt time.Time) (domain.List, error) {
	if err := domain.ValidateListUpdate(readAt); err != nil {
		return domain.List{}, err
	}
	meta, err := encodeMeta(l.Meta)
	if err != nil {
		return domain.List{}, err
	}
	var stored domain.List
	err = r.w.write(ctx, func(tx *sql.Tx) error {
		stored, err = scanList(tx.QueryRowContext(ctx, `UPDATE lists
SET name = :name, name_fold = :name_fold, assignee = :assignee, auto_archive = :auto_archive, auto_delete = :auto_delete,
	meta = :meta, `+stampList+`
WHERE id = :id AND updated_at = :read_at
RETURNING `+listColumns,
			sql.Named("name", l.Name), sql.Named("name_fold", domain.FoldCase(l.Name)), sql.Named("assignee", l.Assignee),
			sql.Named("auto_archive", l.AutoArchive), sql.Named("auto_delete", l.AutoDelete), sql.Named("meta", meta),
			sql.Named("archived", l.Archived), sql.Named("updated_by", l.UpdatedBy.String()), sql.Named("updated_at", toMicro(l.UpdatedAt)),
			sql.Named("id", l.ID), sql.Named("read_at", toMicro(readAt))))
		switch {
		case isUniqueViolation(err):
			return domain.AlreadyExists("list", l.Name)
		case errors.Is(err, sql.ErrNoRows):
			return staleOrMissing(ctx, tx, "lists", "list", l.ID)
		}
		return err
	})
	return stored, err
}

func (r *listRepo) Delete(ctx context.Context, id int64) error {
	return r.w.write(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "DELETE FROM lists WHERE id = ?", id)
		if err != nil {
			return err
		}
		return requireAffected(res, "list", strconv.FormatInt(id, 10))
	})
}
