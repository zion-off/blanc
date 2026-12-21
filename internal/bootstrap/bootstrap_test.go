package bootstrap_test

import (
	"context"
	"github.com/zion-off/blanc/internal/testsupport"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/bootstrap"
	"github.com/zion-off/blanc/internal/config"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/hooks"
	"github.com/zion-off/blanc/internal/xdg"
)

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

func open(t *testing.T, getenv func(string) string, hooks ...config.Hook) (*bootstrap.Session, string) {
	t.Helper()
	dir := t.TempDir()
	opener := bootstrap.Opener{
		Registry: bootstrap.DefaultRegistry(xdg.System()),
		Clock:    app.SystemClock{},
		Getenv:   getenv,
	}
	cfg := config.Config{
		Backend: "sqlite",
		Store:   map[string]string{"path": filepath.Join(dir, "blanc.db")},
		Hooks:   hooks,
	}
	session, err := opener.Open(context.Background(), cfg, discard)
	if err != nil {
		t.Fatal(err)
	}
	return session, dir
}

func TestSession_HooksRunAndCloseWaitsForThem(t *testing.T) {
	testsupport.RequirePOSIX(t)
	probe := filepath.Join(t.TempDir(), "seen")
	hook := config.Hook{Event: "item.status_changed", Status: "done", Run: `sleep 0.2; echo "$BLANC_ITEM_TITLE" > ` + probe}
	session, _ := open(t, func(string) string { return "" }, hook)

	ctx := context.Background()
	list, _ := session.Services.Lists.Create(ctx, "Work", "")
	written, _ := session.Services.Items.Add(ctx, list.ID, domain.PlaceBottom(), []domain.ItemDraft{{Title: "finish it"}})
	if _, err := session.Services.Items.Toggle(ctx, written.Items[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(probe)
	if err != nil || strings.TrimSpace(string(data)) != "finish it" {
		t.Errorf("hook output = %q, %v; Close must wait for running hooks", data, err)
	}
}

func TestSession_HooksAreDisabledInsideAHook(t *testing.T) {
	testsupport.RequirePOSIX(t)
	probe := filepath.Join(t.TempDir(), "seen")
	hook := config.Hook{Event: "*", Run: "touch " + probe}
	session, _ := open(t, func(k string) string {
		if k == "BLANC_IN_HOOK" {
			return "1"
		}
		return ""
	}, hook)

	session.Services.Lists.Create(context.Background(), "Work", "")
	session.Close()
	if _, err := os.Stat(probe); err == nil {
		t.Error("hook ran inside a hook; a hook that calls blanc would recurse forever")
	}
}

type countingExecutor struct{ runs atomic.Int64 }

func (c *countingExecutor) Execute(context.Context, string, []byte, []string) (hooks.Result, error) {
	c.runs.Add(1)
	return hooks.Result{}, nil
}

func TestSession_HooksDoNotStartOnceTheOpenContextIsCancelled(t *testing.T) {
	exec := &countingExecutor{}
	opener := bootstrap.Opener{
		Registry:     bootstrap.DefaultRegistry(xdg.System()),
		Clock:        app.SystemClock{},
		HookExecutor: exec,
		Getenv:       func(string) string { return "" },
	}
	cfg := config.Config{
		Backend: "sqlite",
		Store:   map[string]string{"path": filepath.Join(t.TempDir(), "blanc.db")},
		Hooks:   []config.Hook{{Event: "*", Run: "count"}},
	}
	interrupted, cancel := context.WithCancel(context.Background())
	session, err := opener.Open(interrupted, cfg, discard)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	if _, err := session.Services.Lists.Create(context.Background(), "Work", ""); err != nil {
		t.Fatal(err)
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	if got := exec.runs.Load(); got != 0 {
		t.Errorf("%d hooks started after the interrupt, want 0", got)
	}
}

func TestSession_WithoutHooksStillWorks(t *testing.T) {
	session, _ := open(t, nil)
	if _, err := session.Services.Lists.Create(context.Background(), "Work", ""); err != nil {
		t.Fatal(err)
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestOpener_UnknownBackend(t *testing.T) {
	opener := bootstrap.Opener{Registry: bootstrap.DefaultRegistry(xdg.System()), Clock: app.SystemClock{}}
	_, err := opener.Open(context.Background(), config.Config{Backend: "nope"}, discard)
	if err == nil || !strings.Contains(err.Error(), `unknown backend "nope"`) {
		t.Errorf("got %v", err)
	}
}
