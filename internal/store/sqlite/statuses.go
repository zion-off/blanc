package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/zion-off/blanc/internal/domain"
)

type statusRepo struct {
	db *sql.DB
}

const statusColumns = "key, name, category, builtin, position"

func scanStatus(row scanner) (domain.Status, error) {
	var (
		s        domain.Status
		category string
	)
	if err := row.Scan(&s.Key, &s.Name, &category, &s.Builtin, &s.Position); err != nil {
		return domain.Status{}, err
	}
	s.Category = domain.Category(category)
	return s, nil
}

func (r *statusRepo) Create(ctx context.Context, s domain.Status) error {
	_, err := r.db.ExecContext(ctx,
		"INSERT INTO statuses (key, name, category, builtin, position) SELECT ?, ?, ?, 0, COALESCE(MAX(position) + 1, 0) FROM statuses",
		s.Key, s.Name, string(s.Category))
	if isUniqueViolation(err) {
		return domain.AlreadyExists("status", s.Key)
	}
	return err
}

func (r *statusRepo) Get(ctx context.Context, key string) (domain.Status, error) {
	s, err := scanStatus(r.db.QueryRowContext(ctx, "SELECT "+statusColumns+" FROM statuses WHERE key = ?", key))
	return s, notFoundIfNoRows(err, "status", key)
}

func (r *statusRepo) All(ctx context.Context) ([]domain.Status, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+statusColumns+" FROM statuses ORDER BY position, key")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var statuses []domain.Status
	for rows.Next() {
		s, err := scanStatus(rows)
		if err != nil {
			return nil, err
		}
		statuses = append(statuses, s)
	}
	return statuses, rows.Err()
}

func (r *statusRepo) Delete(ctx context.Context, key string) error {
	res, err := r.db.ExecContext(ctx, "DELETE FROM statuses WHERE key = ?", key)
	if isForeignKeyViolation(err) {
		return r.inUse(ctx, key)
	}
	if err != nil {
		return err
	}
	return requireAffected(res, "status", key)
}

func (r *statusRepo) inUse(ctx context.Context, key string) error {
	var count int
	if err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM items WHERE status = ?", key).Scan(&count); err != nil {
		return err
	}
	return domain.InUse("status", key, fmt.Sprintf("%d items use it; move them to another status first", count))
}

func seedBuiltins(ctx context.Context, db *sql.DB) error {
	builtins := domain.BuiltinStatuses()
	var present int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM statuses WHERE builtin = 1").Scan(&present); err != nil {
		return err
	}
	if present == len(builtins) {
		return nil
	}
	for _, s := range builtins {
		_, err := db.ExecContext(ctx,
			"INSERT INTO statuses (key, name, category, builtin, position) VALUES (?, ?, ?, 1, ?) ON CONFLICT (key) DO NOTHING",
			s.Key, s.Name, string(s.Category), s.Position)
		if err != nil {
			return fmt.Errorf("seed status %q: %w", s.Key, err)
		}
	}
	return nil
}
