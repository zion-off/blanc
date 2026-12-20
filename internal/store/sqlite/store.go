package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store"
	"github.com/zion-off/blanc/internal/xdg"
)

const (
	Name            = "sqlite"
	OptionPath      = "path"
	defaultFileName = "blanc.db"
	retainedChanges = 10000
)

type Store struct {
	db       *sql.DB
	path     string
	lists    *listRepo
	items    *itemRepo
	statuses *statusRepo
	feed     *feed
	log      *slog.Logger
}

func Factory(dirs xdg.Dirs) store.Factory {
	return func(ctx context.Context, spec store.Spec, log *slog.Logger) (app.Store, error) {
		path, err := dirs.ExpandHome(spec.Options.Get(OptionPath, filepath.Join(dirs.DataHome(), "blanc", defaultFileName)))
		if err != nil {
			log.Error("resolve database path failed", "component", "sqlite", "error", err)
			return nil, fmt.Errorf("resolve database path: %w", err)
		}
		return Open(ctx, path, spec.Builtins, log)
	}
}

// Open opens the database at path, creating it when it is missing, and
// adds any of builtins it does not have yet.
func Open(ctx context.Context, path string, builtins []domain.Status, log *slog.Logger) (*Store, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		log.Error("resolve database path failed", "component", "sqlite", "path", path, "error", err)
		return nil, fmt.Errorf("resolve database path %s: %w", path, err)
	}
	log = log.With("component", "sqlite", "path", abs)
	dir := filepath.Dir(abs)
	created := missingDirs(dir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.Error("create data directory failed", "error", err)
		removeDirs(created, log)
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	s, err := open(ctx, abs, builtins, log)
	if err != nil {
		log.Error("open database failed", "error", err)
		removeDirs(created, log)
		return nil, err
	}
	return s, nil
}

func open(ctx context.Context, path string, builtins []domain.Status, log *slog.Logger) (*Store, error) {
	db, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	w := &writer{db: db}
	if err := prepare(ctx, w, builtins, log); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{
		db:       db,
		path:     path,
		lists:    &listRepo{db: db, w: w},
		items:    &itemRepo{db: db, w: w},
		statuses: &statusRepo{db: db, w: w},
		feed:     &feed{db: db, path: path, log: log},
		log:      log,
	}, nil
}

func prepare(ctx context.Context, w *writer, builtins []domain.Status, log *slog.Logger) error {
	if err := w.db.PingContext(ctx); err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	if err := migrate(ctx, w.db, log); err != nil {
		return err
	}
	if err := seedBuiltins(ctx, w, builtins); err != nil {
		return err
	}
	return pruneChanges(ctx, w.db, log)
}

func dsn(path string) string {
	q := url.Values{}
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "synchronous(NORMAL)")
	q.Add("_pragma", "foreign_keys(1)")
	q.Set("_txlock", "immediate")
	u := url.URL{Scheme: "file", Path: uriPath(path), RawQuery: q.Encode()}
	return u.String()
}

func uriPath(abs string) string {
	path := filepath.ToSlash(abs)
	if !strings.HasPrefix(path, "/") {
		return "/" + path
	}
	return path
}

func pruneChanges(ctx context.Context, db *sql.DB, log *slog.Logger) error {
	var count int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM changes").Scan(&count); err != nil {
		return fmt.Errorf("count changes: %w", err)
	}
	if count <= retainedChanges*2 {
		return nil
	}
	res, err := db.ExecContext(ctx, "DELETE FROM changes WHERE seq <= (SELECT MAX(seq) FROM changes) - ?", retainedChanges)
	if err != nil {
		return fmt.Errorf("prune changes: %w", err)
	}
	removed, _ := res.RowsAffected()
	log.Info("change log pruned", "removed", removed)
	return nil
}

func (s *Store) Lists() app.ListRepository { return s.lists }

func (s *Store) Items() app.ItemRepository { return s.items }

func (s *Store) Statuses() app.StatusRepository { return s.statuses }

func (s *Store) Changes() app.ChangeFeed { return s.feed }

func (s *Store) Close() error {
	s.log.Debug("closing store")
	return s.db.Close()
}
