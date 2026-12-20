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
	if err := f.db.QueryRowContext(ctx, "SELECT COALESCE((SELECT seq FROM sqlite_sequence WHERE name = 'changes'), 0)").Scan(&cursor); err != nil {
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
	from := s.cursor
	changes, read, err := s.pending(ctx, s.currentScope())
	switch {
	case errors.Is(err, errTrimmed):
		s.log.Warn("the change log was trimmed past changes not yet delivered; asking for a resync", "cursor", from, "skipped_to", s.cursor)
		s.send(ctx, domain.Change{Op: domain.OpResync})
		return
	case err != nil:
		s.log.Error("read pending changes failed", "error", err)
		if s.cursor != from {
			s.send(ctx, domain.Change{Op: domain.OpResync})
		}
		return
	}
	for _, change := range changes {
		if !s.send(ctx, change) {
			return
		}
	}
	s.log.Debug("changes delivered", "read", read, "delivered", len(changes))
}

func (s *subscription) currentScope() domain.ChangeScope {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.scope
}

// errTrimmed reports that the change log was trimmed past changes the
// subscription had not read.
var errTrimmed = errors.New("change log trimmed past the cursor")

// pending reads the changes committed after the cursor, moves the cursor
// past them, and returns those in scope with their records. Sequence
// numbers have no holes, so a change that does not follow the cursor means
// the log was trimmed past it: the cursor then skips to the newest change
// and pending returns errTrimmed.
func (s *subscription) pending(ctx context.Context, scope domain.ChangeScope) (changes []domain.Change, read int, err error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT seq, entity, op, list_id, ref, previous_list_id, record FROM changes WHERE seq > ? ORDER BY seq", s.cursor)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			seq    int64
			c      domain.Change
			record sql.RawBytes
		)
		if err := rows.Scan(&seq, &c.Entity, &c.Op, &c.ListID, &c.Ref, &c.PreviousListID, &record); err != nil {
			return nil, read, err
		}
		if seq != s.cursor+1 {
			rows.Close()
			return nil, read, s.skipTrimmed(ctx)
		}
		s.cursor = seq
		read++
		if !c.InScope(scope) {
			continue
		}
		if len(record) > 0 {
			if err := attachRecord(&c, record); err != nil {
				return nil, read, err
			}
		}
		changes = append(changes, c)
	}
	return changes, read, rows.Err()
}

func (s *subscription) skipTrimmed(ctx context.Context) error {
	if err := s.db.QueryRowContext(ctx, "SELECT MAX(seq) FROM changes").Scan(&s.cursor); err != nil {
		return err
	}
	return errTrimmed
}

func (s *subscription) send(ctx context.Context, change domain.Change) bool {
	select {
	case s.out <- change:
		return true
	case <-ctx.Done():
		return false
	}
}
