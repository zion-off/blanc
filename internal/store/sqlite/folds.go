package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strings"
	"unicode"

	"github.com/zion-off/blanc/internal/domain"
)

type storedName struct {
	id   int64
	name string
	fold string
}

func foldListNames(ctx context.Context, tx *sql.Tx, log *slog.Logger) error {
	names, err := readListNames(ctx, tx)
	if err != nil {
		return err
	}
	keepers := make(map[string]int64, len(names))
	var clashes []storedName
	for _, n := range names {
		if _, taken := keepers[n.fold]; taken {
			clashes = append(clashes, n)
			continue
		}
		keepers[n.fold] = n.id
		if err := setListName(ctx, tx, n.id, n.name, n.fold); err != nil {
			return err
		}
	}
	for _, n := range clashes {
		renamed := uniqueName(n.name, keepers)
		fold := domain.FoldCase(renamed)
		keepers[fold] = n.id
		if err := setListName(ctx, tx, n.id, renamed, fold); err != nil {
			return err
		}
		log.Warn("list renamed: its name matched another list's name ignoring case",
			"list_id", n.id, "from", n.name, "to", renamed, "kept_by_list_id", keepers[n.fold])
	}
	return nil
}

func readListNames(ctx context.Context, tx *sql.Tx) ([]storedName, error) {
	rows, err := tx.QueryContext(ctx, "SELECT id, name FROM lists ORDER BY id")
	if err != nil {
		return nil, fmt.Errorf("read list names: %w", err)
	}
	defer rows.Close()
	var names []storedName
	for rows.Next() {
		var n storedName
		if err := rows.Scan(&n.id, &n.name); err != nil {
			return nil, fmt.Errorf("read list names: %w", err)
		}
		n.fold = domain.FoldCase(n.name)
		names = append(names, n)
	}
	return names, rows.Err()
}

func setListName(ctx context.Context, tx *sql.Tx, id int64, name, fold string) error {
	if _, err := tx.ExecContext(ctx, "UPDATE lists SET name = ?, name_fold = ? WHERE id = ?", name, fold, id); err != nil {
		return fmt.Errorf("store folded name of list %d: %w", id, err)
	}
	return nil
}

func uniqueName(name string, taken map[string]int64) string {
	for n := 2; ; n++ {
		suffix := fmt.Sprintf(" (%d)", n)
		candidate := cutRunes(name, domain.MaxNameLen-len([]rune(suffix))) + suffix
		if _, exists := taken[domain.FoldCase(candidate)]; !exists {
			return candidate
		}
	}
}

func cutRunes(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return strings.TrimRightFunc(string(runes[:max]), unicode.IsSpace)
}
