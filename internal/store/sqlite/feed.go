package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

const (
	debounce      = 15 * time.Millisecond
	changesBuffer = 64
)

type feed struct {
	db   *sql.DB
	path string
	log  *slog.Logger
}

func (f *feed) Subscribe(ctx context.Context) (app.Subscription, error) {
	path := filepath.Clean(f.path)
	identity, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("stat database file: %w", err)
	}
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, fmt.Errorf("create file watcher: %w", err)
	}
	if err := watcher.Add(filepath.Dir(f.path)); err != nil {
		watcher.Close()
		return nil, fmt.Errorf("watch %s: %w", filepath.Dir(f.path), err)
	}
	var cursor int64
	if err := f.db.QueryRowContext(ctx, "SELECT COALESCE(MAX(seq), 0) FROM changes").Scan(&cursor); err != nil {
		watcher.Close()
		return nil, fmt.Errorf("read change cursor: %w", err)
	}
	runCtx, cancel := context.WithCancel(context.Background())
	sub := &subscription{
		db:       f.db,
		base:     filepath.Base(path),
		path:     path,
		identity: identity,
		watcher:  watcher,
		cursor:   cursor,
		out:      make(chan domain.Change, changesBuffer),
		cancel:   cancel,
		log:      f.log.With("component", "sqlite-feed"),
	}
	sub.wg.Add(1)
	go sub.run(runCtx)
	go func() {
		select {
		case <-ctx.Done():
		case <-runCtx.Done():
		}
		sub.Close()
	}()
	sub.log.Debug("subscribed", "cursor", cursor)
	return sub, nil
}

type subscription struct {
	db       *sql.DB
	base     string
	path     string
	identity os.FileInfo
	watcher  *fsnotify.Watcher
	cursor   int64
	out      chan domain.Change
	cancel   context.CancelFunc
	wg       sync.WaitGroup
	log      *slog.Logger

	mu        sync.RWMutex
	scope     domain.ChangeScope
	closeOnce sync.Once
}

func (s *subscription) Changes() <-chan domain.Change { return s.out }

func (s *subscription) Watch(scope domain.ChangeScope) {
	s.mu.Lock()
	s.scope = domain.ChangeScope{AllLists: scope.AllLists, ListIDs: append([]int64(nil), scope.ListIDs...)}
	s.mu.Unlock()
	s.log.Debug("scope changed", "all_lists", scope.AllLists, "list_ids", scope.ListIDs)
}

func (s *subscription) Close() error {
	var err error
	s.closeOnce.Do(func() {
		s.cancel()
		err = s.watcher.Close()
		s.wg.Wait()
		s.log.Debug("unsubscribed")
	})
	return err
}

func (s *subscription) run(ctx context.Context) {
	defer s.wg.Done()
	defer close(s.out)
	defer s.cancel()
	var settle <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case event, ok := <-s.watcher.Events:
			if !ok {
				return
			}
			if s.databaseGone(event) {
				return
			}
			if settle == nil && s.relevant(event) {
				settle = time.After(debounce)
			}
		case err, ok := <-s.watcher.Errors:
			if !ok {
				return
			}
			s.log.Warn("file watcher error", "error", err)
			if errors.Is(err, fsnotify.ErrEventOverflow) {
				s.send(ctx, domain.Change{Op: domain.OpResync})
			}
		case <-settle:
			settle = nil
			s.deliver(ctx)
		}
	}
}

func (s *subscription) relevant(event fsnotify.Event) bool {
	name := filepath.Base(event.Name)
	return name == s.base || name == s.base+"-wal"
}

func (s *subscription) databaseGone(event fsnotify.Event) bool {
	if !event.Has(fsnotify.Create) && !event.Has(fsnotify.Remove) && !event.Has(fsnotify.Rename) {
		return false
	}
	name := filepath.Clean(event.Name)
	if name != s.path && name != filepath.Dir(s.path) {
		return false
	}
	info, err := os.Stat(s.path)
	if err == nil && os.SameFile(s.identity, info) {
		return false
	}
	attrs := []any{"event", event.Op.String(), "event_path", event.Name}
	if err != nil {
		attrs = append(attrs, "error", err)
	}
	s.log.Error("database file removed or replaced; change feed closed", attrs...)
	return true
}

func (s *subscription) deliver(ctx context.Context) {
	changes, err := s.pending(ctx)
	if err != nil {
		s.log.Error("read pending changes failed", "error", err)
		return
	}
	s.mu.RLock()
	scope := s.scope
	s.mu.RUnlock()

	delivered := 0
	for _, change := range changes {
		if !change.InScope(scope) {
			continue
		}
		if !s.send(ctx, change) {
			return
		}
		delivered++
	}
	s.log.Debug("changes delivered", "read", len(changes), "delivered", delivered)
}

// pending reads the changes committed after the cursor and moves the
// cursor past them.
func (s *subscription) pending(ctx context.Context) ([]domain.Change, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT seq, entity, op, list_id, ref, previous_list_id, COALESCE(record, '') FROM changes WHERE seq > ? ORDER BY seq", s.cursor)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var changes []domain.Change
	for rows.Next() {
		var (
			seq    int64
			c      domain.Change
			record string
		)
		if err := rows.Scan(&seq, &c.Entity, &c.Op, &c.ListID, &c.Ref, &c.PreviousListID, &record); err != nil {
			return nil, err
		}
		s.cursor = seq
		if record != "" {
			if err := attachRecord(&c, record); err != nil {
				return nil, err
			}
		}
		changes = append(changes, c)
	}
	return changes, rows.Err()
}

func (s *subscription) send(ctx context.Context, change domain.Change) bool {
	select {
	case s.out <- change:
		return true
	case <-ctx.Done():
		return false
	}
}
