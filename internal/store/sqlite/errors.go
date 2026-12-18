package sqlite

import (
	"database/sql"
	"errors"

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
	// ON DELETE RESTRICT surfaces as SQLITE_CONSTRAINT_TRIGGER, not _FOREIGNKEY.
	code := se.Code()
	return code == sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY || code == sqlite3.SQLITE_CONSTRAINT_TRIGGER
}

func notFoundIfNoRows(err error, entity, ref string) error {
	if errors.Is(err, sql.ErrNoRows) {
		return domain.NotFound(entity, ref)
	}
	return err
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
