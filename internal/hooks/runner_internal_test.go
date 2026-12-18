package hooks

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

type executorFunc func(ctx context.Context) (Result, error)

func (f executorFunc) Execute(ctx context.Context, _ string, _ []byte, _ []string) (Result, error) {
	return f(ctx)
}

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func createdEvent(id int64) domain.Event {
	return domain.Event{Name: domain.EventItemCreated, Item: &domain.Item{ID: id, ListID: 1, Title: "t", Status: domain.StatusTodo}}
}

func TestRunner_BoundsConcurrentHooksAndRunsEveryQueuedOne(t *testing.T) {
	var running, peak, ran atomic.Int64
	slow := executorFunc(func(context.Context) (Result, error) {
		now := running.Add(1)
		for {
			old := peak.Load()
			if now <= old || peak.CompareAndSwap(old, now) {
				break
			}
		}
		time.Sleep(5 * time.Millisecond)
		running.Add(-1)
		ran.Add(1)
		return Result{}, nil
	})
	r := NewRunner([]Spec{{Event: "item.created", Run: "slow"}}, slow, quietLog())
	for i := range 300 {
		r.Publish(context.Background(), createdEvent(int64(i+1)))
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	if got := ran.Load(); got != 300 {
		t.Errorf("ran %d hooks, want all 300", got)
	}
	if got := peak.Load(); got < 2 || got > 8 {
		t.Errorf("peak concurrency %d, want between 2 and 8", got)
	}
}

func TestRunner_PublishRacingCloseNeverStartsAHookAfterClose(t *testing.T) {
	var late int64
	for range 50 {
		var closed atomic.Bool
		var startedLate atomic.Int64
		exec := executorFunc(func(context.Context) (Result, error) {
			if closed.Load() {
				startedLate.Add(1)
			}
			return Result{}, nil
		})
		r := NewRunner([]Spec{{Event: "*", Run: "count"}}, exec, quietLog())
		var gate, publishers sync.WaitGroup
		var once sync.Once
		publishing := make(chan struct{})
		gate.Add(1)
		for p := range 8 {
			publishers.Add(1)
			go func() {
				defer publishers.Done()
				gate.Wait()
				for k := range 10 {
					r.Publish(context.Background(), createdEvent(int64(p*10+k+1)))
					once.Do(func() { close(publishing) })
				}
			}()
		}
		gate.Done()
		<-publishing
		if err := r.Close(); err != nil {
			t.Fatal(err)
		}
		closed.Store(true)
		publishers.Wait()
		if err := r.Close(); err != nil {
			t.Fatal(err)
		}
		late += startedLate.Load()
	}
	if late > 0 {
		t.Errorf("%d hooks started after Close returned", late)
	}
}

func TestRunner_CloseWithoutPublishReturns(t *testing.T) {
	r := NewRunner([]Spec{{Event: "*", Run: "never"}}, executorFunc(func(context.Context) (Result, error) { return Result{}, nil }), quietLog())
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestRunner_InterruptSkipsQueuedHooksAndLetsRunningOnesFinish(t *testing.T) {
	var started, finished atomic.Int64
	hold := make(chan struct{})
	exec := executorFunc(func(ctx context.Context) (Result, error) {
		started.Add(1)
		<-hold
		if ctx.Err() == nil {
			finished.Add(1)
		}
		return Result{}, nil
	})
	var logs lockedBuffer
	interrupt := make(chan struct{})
	r := NewRunner([]Spec{{Event: "item.created", Run: "held"}}, exec, slog.New(slog.NewTextHandler(&logs, nil)), WithInterrupt(interrupt))
	for i := range 20 {
		r.Publish(context.Background(), createdEvent(int64(i+1)))
	}
	deadline := time.Now().Add(5 * time.Second)
	for started.Load() < maxConcurrentHooks {
		if time.Now().After(deadline) {
			t.Fatalf("only %d hooks started, want %d", started.Load(), maxConcurrentHooks)
		}
		time.Sleep(time.Millisecond)
	}
	close(interrupt)
	time.Sleep(50 * time.Millisecond)
	close(hold)
	closed := make(chan struct{})
	go func() {
		r.Close()
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not return after the interrupt")
	}
	r.Publish(context.Background(), createdEvent(99))
	if got := started.Load(); got != maxConcurrentHooks {
		t.Errorf("%d hooks started, want only the %d that were running at the interrupt", got, maxConcurrentHooks)
	}
	if got := finished.Load(); got != maxConcurrentHooks {
		t.Errorf("%d running hooks finished with a live context, want %d", got, maxConcurrentHooks)
	}
	if got := strings.Count(logs.String(), "level=WARN msg=\"hook skipped: interrupted before it started\""); got != 12 {
		t.Errorf("%d skipped hooks logged, want 12:\n%s", got, logs.String())
	}
}

func TestRunner_HookPublishedAfterInterruptDoesNotStart(t *testing.T) {
	var started atomic.Int64
	interrupt := make(chan struct{})
	close(interrupt)
	exec := executorFunc(func(context.Context) (Result, error) {
		started.Add(1)
		return Result{}, nil
	})
	r := NewRunner([]Spec{{Event: "*", Run: "late"}}, exec, quietLog(), WithInterrupt(interrupt))
	for i := range 50 {
		r.Publish(context.Background(), createdEvent(int64(i+1)))
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	if got := started.Load(); got != 0 {
		t.Errorf("%d hooks started after the interrupt, want 0", got)
	}
}
