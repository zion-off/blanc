package sqlite

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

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
// one transaction, and returns the lists as that transaction read and wrote
// them.
func (r *retentionRepo) Sweep(ctx context.Context, s domain.Sweep) (domain.SweepResult, error) {
	if err := domain.ValidateSweep(s); err != nil {
		return domain.SweepResult{}, err
	}
	var out domain.SweepResult
	err := r.w.write(ctx, func(tx *sql.Tx) error {
		var err error
		if !s.DeleteArchivedBefore.IsZero() {
			if out.Deleted, err = sweepDelete(ctx, tx, s.DeleteArchivedBefore); err != nil {
				return err
			}
		}
		if !s.ArchiveIdleBefore.IsZero() {
			out.Archived, err = sweepArchive(ctx, tx, s)
		}
		return err
	})
	if err != nil {
		return domain.SweepResult{}, err
	}
	return out, nil
}

// sweepDelete deletes the archived lists with auto_delete archived before
// the cut-off and returns them as they were, in id order.
func sweepDelete(ctx context.Context, tx *sql.Tx, before time.Time) ([]domain.List, error) {
	deleted, err := queryLists(ctx, tx,
		"DELETE FROM lists WHERE archived AND auto_delete AND archived_at < ? RETURNING "+listColumns, toMicro(before))
	sortByID(deleted)
	return deleted, err
}

// sweepArchive archives the lists with auto_archive last active before the
// sweep's cut-off and returns each as it was and as stored, in id order.
func sweepArchive(ctx context.Context, tx *sql.Tx, s domain.Sweep) ([]domain.ArchivedList, error) {
	idle, err := queryLists(ctx, tx,
		"SELECT "+listColumns+" FROM lists WHERE NOT archived AND auto_archive AND activity_at < ? ORDER BY id", toMicro(s.ArchiveIdleBefore))
	if err != nil || len(idle) == 0 {
		return nil, err
	}
	ids := make([]int64, len(idle))
	for i, l := range idle {
		ids[i] = l.ID
	}
	stored, err := queryLists(ctx, tx,
		"UPDATE lists SET "+stampList+" WHERE id IN (SELECT value FROM json_each(:ids)) RETURNING "+listColumns,
		sql.Named("archived", true), sql.Named("updated_by", s.By.String()), sql.Named("updated_at", toMicro(s.Now)),
		sql.Named("ids", jsonIDs(ids)))
	if err != nil {
		return nil, err
	}
	storedByID := make(map[int64]domain.List, len(stored))
	for _, l := range stored {
		storedByID[l.ID] = l
	}
	archived := make([]domain.ArchivedList, len(idle))
	for i, before := range idle {
		after, ok := storedByID[before.ID]
		if !ok {
			return nil, fmt.Errorf("sweep read list %d as idle but did not archive it", before.ID)
		}
		archived[i] = domain.ArchivedList{Before: before, After: after}
	}
	return archived, nil
}

func sortByID(lists []domain.List) {
	slices.SortFunc(lists, func(a, b domain.List) int { return cmp.Compare(a.ID, b.ID) })
}
