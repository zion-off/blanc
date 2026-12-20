package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/zion-off/blanc/internal/domain"
)

type statusRepo struct {
	db *sql.DB
	w  *writer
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

func (r *statusRepo) Create(ctx context.Context, s domain.Status) (domain.Status, error) {
	var stored domain.Status
	err := r.w.write(ctx, func(tx *sql.Tx) error {
		var err error
		stored, err = scanStatus(tx.QueryRowContext(ctx,
			"INSERT INTO statuses (key, name, category, builtin, position) SELECT ?, ?, ?, 0, COALESCE(MAX(position) + 1, 0) FROM statuses RETURNING "+statusColumns,
			s.Key, s.Name, string(s.Category)))
		if isUniqueViolation(err) {
			return domain.AlreadyExists("status", s.Key)
		}
		return err
	})
	return stored, err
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
	return r.w.write(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "DELETE FROM statuses WHERE key = ?", key)
		if isForeignKeyViolation(err) {
			return inUse(ctx, tx, key)
		}
		if err != nil {
			return err
		}
		return requireAffected(res, "status", key)
	})
}

func inUse(ctx context.Context, tx *sql.Tx, key string) error {
	var count int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM items WHERE status = ?", key).Scan(&count); err != nil {
		return err
	}
	return domain.InUse("status", key, fmt.Sprintf("%d items use it; move them to another status first", count))
}

// seedBuiltins adds the built-in statuses the store does not have yet and
// leaves existing ones alone. It writes only when one is missing, and the
// insert ignores a status another process added in the meantime.
func seedBuiltins(ctx context.Context, w *writer, builtins []domain.Status) error {
	missing, err := missingStatuses(ctx, w.db, builtins)
	if err != nil || len(missing) == 0 {
		return err
	}
	return w.write(ctx, func(tx *sql.Tx) error {
		for _, s := range missing {
			_, err := tx.ExecContext(ctx,
				"INSERT INTO statuses (key, name, category, builtin, position) VALUES (?, ?, ?, 1, ?) ON CONFLICT (key) DO NOTHING",
				s.Key, s.Name, string(s.Category), s.Position)
			if err != nil {
				return fmt.Errorf("seed status %q: %w", s.Key, err)
			}
		}
		return nil
	})
}

func missingStatuses(ctx context.Context, db *sql.DB, builtins []domain.Status) ([]domain.Status, error) {
	present := map[string]bool{}
	rows, err := db.QueryContext(ctx, "SELECT key FROM statuses")
	if err != nil {
		return nil, fmt.Errorf("read statuses: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		present[key] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var missing []domain.Status
	for _, s := range builtins {
		if !present[s.Key] {
			missing = append(missing, s)
		}
	}
	return missing, nil
}
