package cli_test

import (
	"database/sql"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/zion-off/blanc/internal/cli"
)

func (h *harness) exec(query string, args ...any) {
	h.t.Helper()
	db, err := sql.Open("sqlite", h.dbPath)
	if err != nil {
		h.t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(query, args...); err != nil {
		h.t.Fatalf("%s: %v", query, err)
	}
}

func TestItemAddRejectsCorruptStoredRank(t *testing.T) {
	h := seeded(t)
	for _, title := range []string{"one", "two", "three", "four"} {
		h.must("item", "add", "Work", title)
	}
	h.exec("UPDATE items SET rank = 'Z!' WHERE title = 'one'")
	h.expectExit(cli.ExitFailure, "item", "add", "Work", "five", "--top")
	if !strings.Contains(h.Err.String(), `invalid rank key: "Z!"`) {
		t.Errorf("stderr = %q, want the invalid rank named", h.Err)
	}
}
