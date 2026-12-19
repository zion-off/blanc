package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
)

func TestReportProgress_ReachesTheListenerOfTheContext(t *testing.T) {
	var got []app.Report
	ctx := app.WithProgress(context.Background(), func(r app.Report) { got = append(got, r) })
	child, cancel := context.WithCancel(ctx)
	defer cancel()
	app.ReportProgress(child, app.Report{Source: "claude", Text: "Looking up session abc"})
	if len(got) != 1 || got[0] != (app.Report{Source: "claude", Text: "Looking up session abc"}) {
		t.Fatalf("listener got %+v", got)
	}
}

func TestReportProgress_WithoutAListenerDoesNothing(t *testing.T) {
	app.ReportProgress(context.Background(), app.Report{Source: "claude", Text: "ignored"})
}

func TestProgress_NewestIsTheLatestReportOfAnySourceItStillHolds(t *testing.T) {
	p := app.NewProgress()
	if got := p.Newest(); got != (app.Report{}) {
		t.Fatalf("an empty board shows %+v", got)
	}
	p.Report(app.Report{Source: "claude", Text: "one"})
	p.Report(app.Report{Source: "codex", Text: "two"})
	p.Report(app.Report{Source: "claude", Text: "three"})
	if got := p.Newest(); got != (app.Report{Source: "claude", Text: "three"}) {
		t.Fatalf("newest = %+v, want claude's latest", got)
	}
	p.Forget("claude")
	if got := p.Newest(); got != (app.Report{Source: "codex", Text: "two"}) {
		t.Fatalf("newest after forgetting claude = %+v, want codex's report", got)
	}
}

func TestProgress_SignalsAFreshReportWithoutWaitingForAReader(t *testing.T) {
	p := app.NewProgress()
	done := make(chan struct{})
	go func() {
		p.Report(app.Report{Source: "claude", Text: "one"})
		p.Report(app.Report{Source: "claude", Text: "two"})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("a report waited for someone to read the signal")
	}
	select {
	case <-p.Fresh():
	default:
		t.Fatal("no signal for the fresh reports")
	}
}
