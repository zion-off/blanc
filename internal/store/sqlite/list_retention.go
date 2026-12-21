package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"slices"

	"github.com/zion-off/blanc/internal/domain"
)

// retentionRepo keeps the retention settings in the one row of the
// settings table and runs sweeps. The triggers report each list a sweep
// archives or deletes as a change.
type retentionRepo struct {
	db *sql.DB
	w  *writer
}

func (r *retentionRepo) Get(ctx context.Context) (domain.RetentionSettings, error) {
	s, err := scanRetention(r.db.QueryRowContext(ctx, "SELECT archive_after_days, delete_after_days FROM settings WHERE id = 1"))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.RetentionSettings{}, nil
	}
	return s, err
}

func (r *retentionRepo) Set(ctx context.Context, p domain.RetentionPatch) (domain.RetentionSettings, error) {
	if err := domain.ValidateRetentionPatch(p); err != nil {
		return domain.RetentionSettings{}, err
	}
	var stored domain.RetentionSettings
	err := r.w.write(ctx, func(tx *sql.Tx) error {
		var err error
		stored, err = scanRetention(tx.QueryRowContext(ctx, `INSERT INTO settings (id, archive_after_days, delete_after_days) VALUES (1, ?, ?)
ON CONFLICT (id) DO UPDATE SET
	archive_after_days = COALESCE(excluded.archive_after_days, archive_after_days),
	delete_after_days = COALESCE(excluded.delete_after_days, delete_after_days)
RETURNING archive_after_days, delete_after_days`, p.ArchiveAfterDays, p.DeleteAfterDays))
		return err
	})
	return stored, err
}

func scanRetention(row scanner) (domain.RetentionSettings, error) {
	var s domain.RetentionSettings
	err := row.Scan(&s.ArchiveAfterDays, &s.DeleteAfterDays)
	return s, err
}

// Sweep deletes, and then archives, the lists past the sweep's cut-offs in
// one transaction.
func (r *retentionRepo) Sweep(ctx context.Context, s domain.Sweep) (domain.SweepResult, error) {
	if err := domain.ValidateSweep(s); err != nil {
		return domain.SweepResult{}, err
	}
	var out domain.SweepResult
	err := r.w.write(ctx, func(tx *sql.Tx) error {
		var err error
		if !s.DeleteArchivedBefore.IsZero() {
			out.Deleted, err = sweptIDs(ctx, tx,
				"DELETE FROM lists WHERE archived AND auto_delete AND archived_at < ? RETURNING id", toMicro(s.DeleteArchivedBefore))
			if err != nil {
				return err
			}
		}
		if !s.ArchiveIdleBefore.IsZero() {
			out.Archived, err = sweptIDs(ctx, tx,
				"UPDATE lists SET "+stampList+" WHERE NOT archived AND auto_archive AND activity_at < :idle_before RETURNING id",
				sql.Named("archived", true), sql.Named("updated_by", s.By.String()), sql.Named("updated_at", toMicro(s.Now)),
				sql.Named("idle_before", toMicro(s.ArchiveIdleBefore)))
		}
		return err
	})
	if err != nil {
		return domain.SweepResult{}, err
	}
	return out, nil
}

// sweptIDs runs a statement that returns the ids of the lists it changed,
// and returns them in id order.
func sweptIDs(ctx context.Context, tx *sql.Tx, query string, args ...any) ([]int64, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	slices.Sort(ids)
	return ids, nil
}
