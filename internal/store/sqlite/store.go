package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"

	"github.com/zion-off/blanc/internal/app"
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
	return func(ctx context.Context, opts store.Options, log *slog.Logger) (app.Store, error) {
		path := opts.Get(OptionPath, filepath.Join(dirs.DataHome(), "blanc", defaultFileName))
		return Open(ctx, path, log)
	}
}

func Open(ctx context.Context, path string, log *slog.Logger) (*Store, error) {
	log = log.With("component", "sqlite", "path", path)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	db, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := prepare(ctx, db, log); err != nil {
		db.Close()
		return nil, err
	}
	s := &Store{
		db:       db,
		path:     path,
		lists:    &listRepo{db: db},
		items:    &itemRepo{db: db},
		statuses: &statusRepo{db: db},
		log:      log,
	}
	s.feed = &feed{db: db, path: path, log: log}
	return s, nil
}

func prepare(ctx context.Context, db *sql.DB, log *slog.Logger) error {
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	if err := migrate(ctx, db, log); err != nil {
		return err
	}
	if err := seedBuiltins(ctx, db); err != nil {
		return err
	}
	return pruneChanges(ctx, db, log)
}

func dsn(path string) string {
	q := url.Values{}
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "synchronous(NORMAL)")
	q.Add("_pragma", "foreign_keys(1)")
	q.Set("_txlock", "immediate")
	u := url.URL{Scheme: "file", Path: path, RawQuery: q.Encode()}
	return u.String()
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
