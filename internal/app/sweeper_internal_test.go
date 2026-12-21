package app

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

// countingSweeps is a store with the default retention settings that
// counts the sweeps it is sent.
type countingSweeps struct {
	mu     sync.Mutex
	sweeps int
}

func (*countingSweeps) Get(context.Context) (domain.RetentionSettings, error) {
	return domain.RetentionSettings{}, nil
}

func (*countingSweeps) Set(context.Context, domain.RetentionPatch) (domain.RetentionSettings, error) {
	return domain.RetentionSettings{}, nil
}

func (c *countingSweeps) Sweep(context.Context, domain.Sweep) (domain.SweepResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sweeps++
	return domain.SweepResult{}, nil
}

func (*countingSweeps) All(context.Context) ([]domain.List, error) { return nil, nil }

func (c *countingSweeps) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sweeps
}

func TestSweeperKeep_SweepsAgainEachIntervalUntilItsContextEnds(t *testing.T) {
	store := &countingSweeps{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	sweeper := NewSweeper(store, store, store, &memorySweepLog{}, NewRecorder(SystemClock{}, domain.RetentionAuthor, nil), log)
	sweeper.gate.interval = 10 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		sweeper.Keep(ctx)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for store.count() < 3 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	cancel()
	<-done
	if got := store.count(); got < 3 {
		t.Fatalf("Keep swept %d times in 5s with a 10ms interval, want at least 3", got)
	}
}
