package background_test

import (
	"context"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/background"
)

func TestStop_WaitsForWorkThatFinishesWithinTheGrace(t *testing.T) {
	finished := make(chan struct{})
	task := background.Start(context.Background(), func(ctx context.Context) {
		select {
		case <-time.After(20 * time.Millisecond):
			close(finished)
		case <-ctx.Done():
		}
	})
	task.Stop(5 * time.Second)
	select {
	case <-finished:
	default:
		t.Fatal("Stop ended the work before it finished within the grace")
	}
}

func TestStop_EndsWorkThatOutlastsTheGraceAndWaitsForIt(t *testing.T) {
	returned := make(chan struct{})
	task := background.Start(context.Background(), func(ctx context.Context) {
		<-ctx.Done()
		close(returned)
	})
	start := time.Now()
	task.Stop(10 * time.Millisecond)
	if waited := time.Since(start); waited > 5*time.Second {
		t.Fatalf("Stop waited %v for work that never ends on its own", waited)
	}
	select {
	case <-returned:
	default:
		t.Fatal("Stop returned before the work did")
	}
}

func TestStop_WithoutGraceEndsTheWorkAtOnce(t *testing.T) {
	task := background.Start(context.Background(), func(ctx context.Context) { <-ctx.Done() })
	done := make(chan struct{})
	go func() {
		task.Stop(0)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Stop(0) did not end the work")
	}
}
