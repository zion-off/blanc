package external_test

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store"
	"github.com/zion-off/blanc/internal/store/external"
	"github.com/zion-off/blanc/internal/store/sqlite"
	"github.com/zion-off/blanc/internal/xdg"
)

type blockingLists struct {
	app.ListRepository
	started chan struct{}
	stopped chan error
}

func (b *blockingLists) All(ctx context.Context) ([]domain.List, error) {
	b.started <- struct{}{}
	<-ctx.Done()
	b.stopped <- ctx.Err()
	return nil, ctx.Err()
}

type blockingStore struct {
	app.Store
	lists *blockingLists
}

func (b *blockingStore) Lists() app.ListRepository { return b.lists }

func connectBlocking(t *testing.T, cfg external.Config) (*external.Store, *blockingLists) {
	t.Helper()
	lists := &blockingLists{started: make(chan struct{}, 4), stopped: make(chan error, 4)}
	sqliteFactory := sqlite.Factory(xdg.System())
	open := func(ctx context.Context, opts store.Options, log *slog.Logger) (app.Store, error) {
		st, err := sqliteFactory(ctx, opts, log)
		if err != nil {
			return nil, err
		}
		lists.ListRepository = st.Lists()
		return &blockingStore{Store: st, lists: lists}, nil
	}
	cfg.Options = store.Options{"path": filepath.Join(t.TempDir(), "blanc.db")}
	st, err := external.Connect(context.Background(), newPipeTransport(open), cfg, discard())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st, lists
}

func waitStopped(t *testing.T, lists *blockingLists) {
	t.Helper()
	select {
	case err := <-lists.stopped:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("handler stopped with %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the cancellation never reached the backend handler")
	}
}

func assertStillUsable(t *testing.T, st *external.Store) {
	t.Helper()
	if _, err := st.Lists().Get(context.Background(), 1); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("connection is not usable after the cancelled call: %v", err)
	}
}

func TestCancel_CallerContextReachesServerHandler(t *testing.T) {
	st, lists := connectBlocking(t, external.Config{})
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()

	if _, err := st.Lists().All(ctx); !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, external.ErrRequestTimeout) {
		t.Fatalf("got %v, want the caller's own DeadlineExceeded", err)
	}
	<-lists.started
	waitStopped(t, lists)
	assertStillUsable(t, st)
}

func TestRequestTimeout_CancelsAndNamesTheMethod(t *testing.T) {
	st, lists := connectBlocking(t, external.Config{RequestTimeout: 200 * time.Millisecond})

	start := time.Now()
	_, err := st.Lists().All(context.Background())
	if !errors.Is(err, external.ErrRequestTimeout) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v, want ErrRequestTimeout", err)
	}
	for _, want := range []string{"lists.all", "200ms"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q should mention %q", err, want)
		}
	}
	if took := time.Since(start); took < 150*time.Millisecond || took > 3*time.Second {
		t.Errorf("timed out after %s, want about 200ms", took)
	}
	<-lists.started
	waitStopped(t, lists)
	assertStillUsable(t, st)
}

func TestRequestTimeout_EarlierCallerDeadlineWins(t *testing.T) {
	st, lists := connectBlocking(t, external.Config{RequestTimeout: 10 * time.Second})
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := st.Lists().All(ctx); !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, external.ErrRequestTimeout) {
		t.Fatalf("got %v, want a plain DeadlineExceeded", err)
	}
	<-lists.started
	waitStopped(t, lists)
}

func TestRequestTimeout_CanBeDisabled(t *testing.T) {
	st, lists := connectBlocking(t, external.Config{RequestTimeout: external.NoTimeout})
	ctx, cancel := context.WithCancel(context.Background())
	errs := make(chan error, 1)
	go func() { _, err := st.Lists().All(ctx); errs <- err }()
	<-lists.started

	select {
	case err := <-errs:
		t.Fatalf("call ended on its own with %v; there must be no timeout", err)
	case <-time.After(600 * time.Millisecond):
	}
	cancel()
	if err := <-errs; !errors.Is(err, context.Canceled) || errors.Is(err, external.ErrRequestTimeout) {
		t.Errorf("got %v, want plain context.Canceled", err)
	}
	waitStopped(t, lists)
}
