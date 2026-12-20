package sqlite_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store/sqlite"
)

var epoch = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func openStore(t *testing.T, path string) *sqlite.Store {
	t.Helper()
	st, err := sqlite.Open(context.Background(), path, domain.BuiltinStatuses(), discard())
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func createList(t *testing.T, st *sqlite.Store, name string) domain.List {
	t.Helper()
	l, err := domain.NewList(name, "", domain.UserAuthor, epoch)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Lists().Create(context.Background(), &l); err != nil {
		t.Fatalf("create list %q: %v", name, err)
	}
	return l
}

func createItem(t *testing.T, st *sqlite.Store, listID int64, draft domain.ItemDraft) domain.Item {
	t.Helper()
	it, err := domain.NewItem(listID, draft, domain.UserAuthor, epoch)
	if err != nil {
		t.Fatal(err)
	}
	written, err := st.Items().Create(context.Background(), listID, domain.PlaceBottom(), []domain.ItemInput{it.Input()})
	if err != nil {
		t.Fatalf("create item %q: %v", draft.Title, err)
	}
	return written.Items[0]
}

func itemsOf(t *testing.T, st *sqlite.Store, listID int64, filter domain.ItemFilter) []domain.Item {
	t.Helper()
	lists, err := st.Items().ByLists(context.Background(), domain.ListsOf(listID), filter)
	if err != nil {
		t.Fatalf("items of list %d: %v", listID, err)
	}
	return lists[0].Items
}

func TestListNamesConflictAcrossUnicodeCase(t *testing.T) {
	ctx := context.Background()
	st := openStore(t, filepath.Join(t.TempDir(), "blanc.db"))

	createList(t, st, "Über")
	dup, _ := domain.NewList("über", "", domain.UserAuthor, epoch)
	if err := st.Lists().Create(ctx, &dup); !errors.Is(err, domain.ErrAlreadyExists) {
		t.Errorf("create über while Über exists: got %v, want ErrAlreadyExists", err)
	}

	anger := createList(t, st, "Ärger")
	other := createList(t, st, "Other")
	clash := other
	clash.Name = "ärger"
	if _, err := st.Lists().Update(ctx, clash, other.UpdatedAt); !errors.Is(err, domain.ErrAlreadyExists) {
		t.Errorf("rename Other to ärger while Ärger exists: got %v, want ErrAlreadyExists", err)
	}

	recased := anger
	recased.Name = "ÄRGER"
	if _, err := st.Lists().Update(ctx, recased, anger.UpdatedAt); err != nil {
		t.Errorf("rename Ärger to ÄRGER, its own name in another case: %v", err)
	}

	moved := other
	moved.Name = "Ölung"
	if _, err := st.Lists().Update(ctx, moved, other.UpdatedAt); err != nil {
		t.Fatalf("rename Other to Ölung: %v", err)
	}
	if got, err := st.Lists().FindByName(ctx, "ölung"); err != nil || got.ID != other.ID {
		t.Errorf("FindByName(ölung) after rename = %+v, %v; want list %d", got, err, other.ID)
	}
	reuse, _ := domain.NewList("other", "", domain.UserAuthor, epoch)
	if err := st.Lists().Create(ctx, &reuse); err != nil {
		t.Errorf("create other after Other was renamed away: %v", err)
	}
}

func TestFindByNameFoldsUnicodeCase(t *testing.T) {
	ctx := context.Background()
	st := openStore(t, filepath.Join(t.TempDir(), "blanc.db"))
	summer := createList(t, st, "été")
	createList(t, st, "Winter")

	for _, name := range []string{"été", "éTÉ", "ÉTÉ"} {
		got, err := st.Lists().FindByName(ctx, name)
		if err != nil || got.ID != summer.ID || got.Name != "été" {
			t.Errorf("FindByName(%q) = %+v, %v; want list %d named été", name, got, err, summer.ID)
		}
	}
	if _, err := st.Lists().FindByName(ctx, "ete"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("FindByName(ete) without accents: got %v, want ErrNotFound", err)
	}
}

func TestAssigneeFilterFoldsUnicodeCase(t *testing.T) {
	st := openStore(t, filepath.Join(t.TempDir(), "blanc.db"))
	list := createList(t, st, "Work")
	zoe := createItem(t, st, list.ID, domain.ItemDraft{Title: "hers", Assignee: "ZOË"})
	createItem(t, st, list.ID, domain.ItemDraft{Title: "his", Assignee: "Zoe"})

	if got := itemsOf(t, st, list.ID, domain.ItemFilter{Assignee: "zoë"}); len(got) != 1 || got[0].ID != zoe.ID {
		t.Errorf("assignee zoë = %+v; want only the item assigned to ZOË", got)
	}
}

func TestTextSearchFoldsUnicodeCase(t *testing.T) {
	st := openStore(t, filepath.Join(t.TempDir(), "blanc.db"))
	list := createList(t, st, "Work")
	latin := createItem(t, st, list.ID, domain.ItemDraft{Title: "Plan the ÉTÉ party"})
	greek := createItem(t, st, list.ID, domain.ItemDraft{Title: "Read", Notes: "chapter on ΟΔΥΣΣΕΥΣ"})
	createItem(t, st, list.ID, domain.ItemDraft{Title: "Unrelated"})

	for text, want := range map[string]int64{"été": latin.ID, "Été Party": latin.ID, "οδυσσευς": greek.ID, "Οδυσσεύς": 0} {
		got := itemsOf(t, st, list.ID, domain.ItemFilter{Text: text})
		switch {
		case want == 0 && len(got) != 0:
			t.Errorf("search %q = %+v; want nothing (accents are not case)", text, got)
		case want != 0 && (len(got) != 1 || got[0].ID != want):
			t.Errorf("search %q = %+v; want only item %d", text, got, want)
		}
	}
}

func TestConcurrentCreateOfCaseVariantsAdmitsOne(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "blanc.db")
	stores := []*sqlite.Store{openStore(t, path), openStore(t, path)}

	for round := range 20 {
		names := []string{fmt.Sprintf("Über %d", round), fmt.Sprintf("über %d", round)}
		errs := make([]error, len(names))
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i, name := range names {
			wg.Add(1)
			go func() {
				defer wg.Done()
				l, err := domain.NewList(name, "", domain.UserAuthor, epoch)
				if err != nil {
					errs[i] = err
					return
				}
				<-start
				errs[i] = stores[i].Lists().Create(ctx, &l)
			}()
		}
		close(start)
		wg.Wait()

		created, conflicts := 0, 0
		for _, err := range errs {
			switch {
			case err == nil:
				created++
			case errors.Is(err, domain.ErrAlreadyExists):
				conflicts++
			default:
				t.Fatalf("round %d: unexpected error %v", round, err)
			}
		}
		if created != 1 || conflicts != 1 {
			t.Fatalf("round %d: %d created and %d conflicts, want exactly one of each", round, created, conflicts)
		}
	}
}

func TestMigrationFoldsExistingListNames(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "blanc.db")
	long := strings.Repeat("x", domain.MaxNameLen-1)
	db := openBaseDatabase(t, path)
	insertLists(t, db, "Σοφία", "σοφία", "ςοφία", "σοφία (2)", "Ä"+long, "ä"+long, "Über", "über", "Work")
	db.Close()

	log, logs := capturingLogger()
	st, err := sqlite.Open(ctx, path, domain.BuiltinStatuses(), log)
	if err != nil {
		t.Fatalf("open base database: %v\n%s", err, logs)
	}
	lists, err := st.Lists().All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	cut := "ä" + strings.Repeat("x", domain.MaxNameLen-len(" (2)")-1) + " (2)"
	want := []string{"Σοφία", "σοφία (3)", "ςοφία (4)", "σοφία (2)", "Ä" + long, cut, "Über", "über (2)", "Work"}
	if len(lists) != len(want) {
		t.Fatalf("lists after migration = %+v", lists)
	}
	for i, l := range lists {
		if l.ID != int64(i+1) || l.Name != want[i] {
			t.Errorf("list %d = %d %q, want %d %q", i, l.ID, l.Name, i+1, want[i])
		}
	}
	if n := utf8.RuneCountInString(cut); n != domain.MaxNameLen {
		t.Errorf("cut name has %d characters, want %d", n, domain.MaxNameLen)
	}

	text := logs.String()
	for _, rename := range []struct {
		id       int
		from, to string
	}{{2, "σοφία", "σοφία (3)"}, {3, "ςοφία", "ςοφία (4)"}, {6, "ä" + long, cut}, {8, "über", "über (2)"}} {
		line := logAttrs("list_id", rename.id, "from", rename.from, "to", rename.to)
		if !strings.Contains(text, "level=WARN") || !strings.Contains(text, line) {
			t.Errorf("no WARN for renaming list %d (%s) in logs:\n%s", rename.id, line, text)
		}
	}
	if n := strings.Count(text, "level=WARN"); n != 4 {
		t.Errorf("%d WARN lines, want one per renamed list:\n%s", n, text)
	}
	st.Close()

	log, logs = capturingLogger()
	reopened, err := sqlite.Open(ctx, path, domain.BuiltinStatuses(), log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reopened.Close() })
	if strings.Contains(logs.String(), "level=WARN") {
		t.Errorf("reopening renamed lists again:\n%s", logs)
	}
	dup, _ := domain.NewList("über", "", domain.UserAuthor, epoch)
	if err := reopened.Lists().Create(ctx, &dup); !errors.Is(err, domain.ErrAlreadyExists) {
		t.Errorf("create über after migration: got %v, want ErrAlreadyExists", err)
	}
	if got, err := reopened.Lists().FindByName(ctx, "ΣΟΦΊΑ (3)"); err != nil || got.ID != 2 {
		t.Errorf("FindByName(ΣΟΦΊΑ (3)) = %+v, %v; want list 2", got, err)
	}
}

func TestMigrationFailureRollsBackAndLogs(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "blanc.db")
	db := openBaseDatabase(t, path)
	insertLists(t, db, "Über", "über")
	if _, err := db.Exec("CREATE TRIGGER lists_frozen BEFORE UPDATE ON lists BEGIN SELECT RAISE(ABORT, 'lists are frozen'); END"); err != nil {
		t.Fatal(err)
	}
	db.Close()

	log, logs := capturingLogger()
	if st, err := sqlite.Open(ctx, path, domain.BuiltinStatuses(), log); err == nil {
		st.Close()
		t.Fatal("open succeeded although the name backfill cannot write")
	}
	text := logs.String()
	if !strings.Contains(text, "level=ERROR") || !strings.Contains(text, "lists are frozen") || !strings.Contains(text, "004_list_name_folds.sql") {
		t.Errorf("no ERROR naming the failed migration and its cause:\n%s", text)
	}

	db = openRaw(t, path)
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != 3 {
		t.Errorf("schema version after failed migration = %d, %v; want 3", version, err)
	}
	var columns int
	if err := db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('lists') WHERE name = 'name_fold'").Scan(&columns); err != nil || columns != 0 {
		t.Errorf("name_fold column survived the rollback: %d, %v", columns, err)
	}
}

func logAttrs(args ...any) string {
	var buf strings.Builder
	drop := func(_ []string, a slog.Attr) slog.Attr {
		if a.Key == slog.TimeKey || a.Key == slog.LevelKey || a.Key == slog.MessageKey {
			return slog.Attr{}
		}
		return a
	}
	slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{ReplaceAttr: drop})).Info("", args...)
	return strings.TrimSpace(buf.String())
}

func openRaw(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func openBaseDatabase(t *testing.T, path string) *sql.DB {
	t.Helper()
	db := openRaw(t, path)
	for version, name := range []string{"001_init.sql", "002_item_list_moves.sql", "003_list_archive.sql"} {
		script, err := os.ReadFile(filepath.Join("migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(script)); err != nil {
			t.Fatalf("apply %s: %v", name, err)
		}
		if _, err := db.Exec(fmt.Sprintf("PRAGMA user_version = %d", version+1)); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func insertLists(t *testing.T, db *sql.DB, names ...string) {
	t.Helper()
	for _, name := range names {
		if _, err := db.Exec("INSERT INTO lists (name, created_at, updated_at) VALUES (?, 0, 0)", name); err != nil {
			t.Fatalf("insert list %q: %v", name, err)
		}
	}
}
