package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/zion-off/blanc/internal/domain"
)

func isUniqueViolation(err error) bool {
	var se *sqlite.Error
	if !errors.As(err, &se) {
		return false
	}
	code := se.Code()
	return code == sqlite3.SQLITE_CONSTRAINT_UNIQUE || code == sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY
}

func isForeignKeyViolation(err error) bool {
	var se *sqlite.Error
	if !errors.As(err, &se) {
		return false
	}
	code := se.Code()
	return code == sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY || code == sqlite3.SQLITE_CONSTRAINT_TRIGGER
}

func notFoundIfNoRows(err error, entity, ref string) error {
	if errors.Is(err, sql.ErrNoRows) {
		return domain.NotFound(entity, ref)
	}
	return err
}

func requireUnchanged(ctx context.Context, db *sql.DB, res sql.Result, table, entity string, id int64) error {
	n, err := res.RowsAffected()
	if err != nil || n > 0 {
		return err
	}
	ref := strconv.FormatInt(id, 10)
	var exists int
	err = db.QueryRowContext(ctx, "SELECT 1 FROM "+table+" WHERE id = ?", id).Scan(&exists)
	if err != nil {
		return notFoundIfNoRows(err, entity, ref)
	}
	return domain.Conflict(entity, ref)
}

// staleOrMissing explains why a write checked against the updated_at the
// caller read matched no row: conflict when the record exists, not_found
// when it does not.
func staleOrMissing(ctx context.Context, tx *sql.Tx, table, entity string, id int64) error {
	ref := strconv.FormatInt(id, 10)
	var exists int
	if err := tx.QueryRowContext(ctx, "SELECT 1 FROM "+table+" WHERE id = ?", id).Scan(&exists); err != nil {
		return notFoundIfNoRows(err, entity, ref)
	}
	return domain.Conflict(entity, ref)
}

func requireAffected(res sql.Result, entity, ref string) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return domain.NotFound(entity, ref)
	}
	return nil
}

// explainTooBig turns SQLite's refusal of a value longer than its length
// limit into invalid, naming the limit. Any other error is returned as it
// is.
func explainTooBig(ctx context.Context, db *sql.DB, err error) error {
	var se *sqlite.Error
	if !errors.As(err, &se) || se.Code() != sqlite3.SQLITE_TOOBIG {
		return err
	}
	conn, connErr := db.Conn(ctx)
	if connErr != nil {
		return err
	}
	defer conn.Close()
	limit, limitErr := sqlite.Limit(conn, sqlite3.SQLITE_LIMIT_LENGTH, -1)
	if limitErr != nil {
		return err
	}
	return domain.Invalid("the request exceeds SQLite's limit of %d bytes for one value; split it into smaller requests", limit)
}
