// Package sqlitetest helps tests set up states of a blanc SQLite database
// that no store write produces.
package sqlitetest

import (
	"context"
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

// Ranks returns a function that writes item ranks straight into the blanc
// SQLite database at path, bypassing the store. The contract suite uses it
// to set up tied ranks.
func Ranks(path string) func(ctx context.Context, ranks map[int64]string) error {
	return func(ctx context.Context, ranks map[int64]string) error {
		db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)")
		if err != nil {
			return err
		}
		defer db.Close()
		for id, rank := range ranks {
			if _, err := db.ExecContext(ctx, "UPDATE items SET rank = ? WHERE id = ?", rank, id); err != nil {
				return fmt.Errorf("write rank of item %d: %w", id, err)
			}
		}
		return nil
	}
}
