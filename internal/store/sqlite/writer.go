package sqlite

import (
	"context"
	"database/sql"
	"fmt"
)

// writer runs every write in a transaction that starts with BEGIN
// IMMEDIATE (see dsn), so writers, in this process or another, take turns
// and a write that reads before it writes, as placing an item does, sees
// no other write between the two. beforeCommit runs last in every write
// that succeeded, inside its transaction.
type writer struct {
	db           *sql.DB
	beforeCommit func(ctx context.Context, tx execer) error
}

func (w *writer) write(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin write: %w", err)
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	if err := w.beforeCommit(ctx, tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit write: %w", err)
	}
	return nil
}
