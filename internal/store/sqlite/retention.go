package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
)

// retainedChanges is how many rows of the change log are kept once it is
// trimmed. The log is trimmed when it holds twice as many. A row holds the
// whole record, notes and meta included, so the log stays short: it only
// has to cover the changes a subscriber has not read yet, and one that
// falls further behind is asked to resync.
const retainedChanges = 1000

// retention keeps the change log short: it deletes all but the newest
// keep rows once the log holds twice as many. A subscriber still behind
// the deleted rows finds the gap and asks its client to resync.
type retention struct {
	keep int
	log  *slog.Logger
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func (r retention) trim(ctx context.Context, db execer) error {
	res, err := db.ExecContext(ctx, `DELETE FROM changes
WHERE seq <= (SELECT MAX(seq) FROM changes) - ?
  AND (SELECT MIN(seq) FROM changes) <= (SELECT MAX(seq) FROM changes) - 2 * ?`, r.keep, r.keep)
	if err != nil {
		return fmt.Errorf("trim change log: %w", err)
	}
	if removed, _ := res.RowsAffected(); removed > 0 {
		r.log.Info("change log trimmed", "removed", removed, "kept", r.keep)
	}
	return nil
}
