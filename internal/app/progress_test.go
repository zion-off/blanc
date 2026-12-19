package app_test

import (
	"context"
	"testing"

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
