package bootstrap_test

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/bootstrap"
	"github.com/zion-off/blanc/internal/config"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/plugins"
	"github.com/zion-off/blanc/internal/testsupport"
	"github.com/zion-off/blanc/internal/xdg"
)

const recordingPlugin = `#!/bin/sh
case "$1" in
describe) echo '{"version":"1.2"}' ;;
suggest) echo '{"suggestions":[{"id":"build","label":"Build bot"}]}' ;;
actions) echo '{"actions":[{"id":"open","label":"Open"}]}' ;;
run) echo '{"message":"ran '"$2"'"}' ;;
event)
  sleep 0.2
  { echo "$BLANC_BACKEND|$BLANC_STORE_PATH|$BLANC_BIN|$BLANC_AUTHOR|$BLANC_IN_HOOK"; cat; echo; } >> "$(dirname "$0")/events"
  ;;
esac
`

type pluginSession struct {
	*bootstrap.Session
	dir    string
	db     string
	state  string
	events string
}

func openWithPlugin(t *testing.T, ctx context.Context, getenv func(string) string, hooks ...config.Hook) pluginSession {
	t.Helper()
	return openWithScript(t, ctx, getenv, recordingPlugin, hooks...)
}

func openWithScript(t *testing.T, ctx context.Context, getenv func(string) string, script string, hooks ...config.Hook) pluginSession {
	t.Helper()
	testsupport.RequirePOSIX(t)
	dir := t.TempDir()
	program := filepath.Join(dir, "plugin")
	if err := os.WriteFile(program, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	s := pluginSession{dir: dir, db: filepath.Join(dir, "blanc.db"), state: filepath.Join(dir, "state"), events: filepath.Join(dir, "events")}
	opener := bootstrap.Opener{Registry: bootstrap.DefaultRegistry(xdg.System()), Clock: app.SystemClock{}, Getenv: getenv, StateDir: s.state}
	cfg := config.Config{
		Backend: "sqlite",
		Store:   map[string]string{"path": s.db},
		Hooks:   hooks,
		Plugins: []config.Plugin{{Name: "ci", Command: program}},
	}
	session, err := opener.Open(ctx, cfg, discard)
	if err != nil {
		t.Fatal(err)
	}
	s.Session = session
	return s
}

func (s pluginSession) received(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(s.events)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(data)
}

func noEnv(string) string { return "" }

func lastUpdate(t *testing.T, updates <-chan app.SuggestionUpdate) app.SuggestionUpdate {
	t.Helper()
	var last app.SuggestionUpdate
	timeout := time.After(10 * time.Second)
	for {
		select {
		case u, ok := <-updates:
			if !ok {
				return last
			}
			last = u
		case <-timeout:
			t.Fatal("the suggestion stream never closed")
		}
	}
}

func TestSession_PluginsReceiveEventsSuggestAndOfferActions(t *testing.T) {
	s := openWithPlugin(t, context.Background(), noEnv)
	ctx := context.Background()
	list, err := s.Services.Lists.Create(ctx, "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	written, err := s.Services.Items.Add(ctx, list.ID, domain.PlaceBottom(), []domain.ItemDraft{{Title: "Write", Assignee: "ci:build"}})
	if err != nil {
		t.Fatal(err)
	}
	item := written.Items[0]

	final := lastUpdate(t, s.Services.Assignees.Suggest(ctx, app.ItemSubject(item), ""))
	if final.Err != nil || final.Loading || len(final.All) == 0 || final.All[0] != (app.Suggestion{Assignee: "ci:build", Label: "Build bot"}) {
		t.Errorf("final update = %+v", final)
	}
	actions, err := s.Services.Actions.Actions(ctx, app.ItemSubject(item))
	if err != nil || len(actions) != 1 || actions[0] != (app.Action{Source: "ci", ID: "open", Label: "Open"}) {
		t.Fatalf("actions = %+v, %v", actions, err)
	}
	if message, err := s.Services.Actions.Run(ctx, app.ItemSubject(item), actions[0].Request("")); err != nil || message != "ran open" {
		t.Errorf("run = %q, %v", message, err)
	}

	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	bin, _ := os.Executable()
	got := s.received(t)
	if want := "sqlite|" + s.db + "|" + bin + "|plugin:ci|1\n"; !strings.HasPrefix(got, want) {
		t.Errorf("plugin environment = %q, want %q", got, want)
	}
	if !strings.Contains(got, `"event":"item.created"`) || !strings.Contains(got, `"assignee_id":"build"`) {
		t.Errorf("Close returned before the event was delivered, or the payload is wrong: %q", got)
	}
	if _, err := os.Stat(filepath.Join(s.state, "plugins.json")); err != nil {
		t.Errorf("describe was not cached in the state directory: %v", err)
	}
}

func TestSession_ThePluginsThatCheckLengthenTheSaveDeadline(t *testing.T) {
	s := openWithScript(t, context.Background(), noEnv, "#!/bin/sh\n[ \"$1\" = describe ] && echo '{\"check\":[\"item.updated\"]}'\nexit 0\n")
	defer s.Close()
	if got := s.Services.CheckLimit(); got != plugins.DefaultCheckTimeout {
		t.Errorf("limit = %v, want the plugin's check_timeout %v", got, plugins.DefaultCheckTimeout)
	}
}

func TestSession_PluginsStillReceiveEventsInsideAHook(t *testing.T) {
	probe := filepath.Join(t.TempDir(), "hook-ran")
	inHook := func(k string) string {
		if k == "BLANC_IN_HOOK" {
			return "1"
		}
		return ""
	}
	s := openWithPlugin(t, context.Background(), inHook, config.Hook{Event: "*", Run: "touch " + probe})
	s.Services.Lists.Create(context.Background(), "Work", "ci:build")
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(probe); err == nil {
		t.Error("a hook ran inside a hook")
	}
	if !strings.Contains(s.received(t), `"event":"list.created"`) {
		t.Error("the plugin did not receive the event; BLANC_IN_HOOK only disables hooks")
	}
}

func TestSession_HooksAndPluginsBothReceiveEvents(t *testing.T) {
	probe := filepath.Join(t.TempDir(), "hook-ran")
	s := openWithPlugin(t, context.Background(), noEnv, config.Hook{Event: "list.created", Run: "touch " + probe})
	s.Services.Lists.Create(context.Background(), "Work", "ci:build")
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(probe); err != nil {
		t.Errorf("hook did not run: %v", err)
	}
	if !strings.Contains(s.received(t), `"event":"list.created"`) {
		t.Error("plugin did not receive the event")
	}
}

func TestSession_PluginEventsDoNotStartOnceTheOpenContextIsCancelled(t *testing.T) {
	interrupted, cancel := context.WithCancel(context.Background())
	s := openWithPlugin(t, interrupted, noEnv)
	cancel()
	if _, err := s.Services.Lists.Create(context.Background(), "Work", "ci:build"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if got := s.received(t); got != "" {
		t.Errorf("plugin received %q after the interrupt", got)
	}
}

func TestSession_CloseWaitsForADescribeTheMenuStoppedWaitingFor(t *testing.T) {
	s := openWithScript(t, context.Background(), noEnv, `#!/bin/sh
case "$1" in
describe) sleep 0.6; touch "$(dirname "$0")/described" ;;
suggest) echo '{"suggestions":[{"id":"build"}]}' ;;
esac
`)
	ctx, closeMenu := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer closeMenu()
	started := time.Now()
	if last := lastUpdate(t, s.Services.Assignees.Suggest(ctx, app.ItemSubject(domain.Item{}), "")); len(last.All) != 0 {
		t.Errorf("last update = %+v; a plugin still being described when the menu closes adds nothing", last)
	}
	if elapsed := time.Since(started); elapsed > 500*time.Millisecond {
		t.Errorf("Suggest waited %v for describe after the menu closed at 200ms", elapsed)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(s.dir, "described")); err != nil {
		t.Errorf("Close returned before the describe finished: %v", err)
	}
}

func TestSession_PluginsGetAnAbsoluteStorePathAndOnlyExportableOptions(t *testing.T) {
	testsupport.RequirePOSIX(t)
	dir := t.TempDir()
	t.Chdir(dir)
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(dir, "plugin")
	script := "#!/bin/sh\n[ \"$1\" = event ] && env | grep '^BLANC_STORE_' | sort > \"$(dirname \"$0\")/env\"\nexit 0\n"
	if err := os.WriteFile(program, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	var logs strings.Builder
	log := slog.New(slog.NewTextHandler(&logs, nil))
	opener := bootstrap.Opener{Registry: bootstrap.DefaultRegistry(xdg.System()), Clock: app.SystemClock{}, Getenv: noEnv, StateDir: filepath.Join(dir, "state")}
	cfg := config.Config{
		Backend: "sqlite",
		Store:   map[string]string{"path": "blanc.db", "Api-Url": "secret-value", "busy_timeout": "5s"},
		Plugins: []config.Plugin{{Name: "ci", Command: program}},
	}
	t.Setenv("BLANC_STORE_PATH", "")
	session, err := opener.Open(context.Background(), cfg, log)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.Services.Lists.Create(context.Background(), "Work", "ci:build"); err != nil {
		t.Fatal(err)
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	env, err := os.ReadFile(filepath.Join(dir, "env"))
	if err != nil {
		t.Fatal(err)
	}
	want := "BLANC_STORE_BUSY_TIMEOUT=5s\nBLANC_STORE_PATH=" + filepath.Join(cwd, "blanc.db") + "\n"
	if string(env) != want {
		t.Errorf("plugin saw\n%s\nwant\n%s", env, want)
	}
	if !strings.Contains(logs.String(), `msg="store option not passed to plugins: its name is not lowercase letters, digits and _" component=plugins key=Api-Url`) || strings.Contains(logs.String(), "secret-value") {
		t.Errorf("log = %s", logs.String())
	}
}

const identifyingPlugin = `#!/bin/sh
case "$1" in
describe) echo '{"identify":true}' ;;
identify) echo '{"id":"abc"}' ;;
esac
`

func TestOpen_APluginNamesTheCallerUnlessTheAuthorIsDeclared(t *testing.T) {
	for name, tc := range map[string]struct {
		declared string
		want     string
	}{
		"undeclared": {want: "ci:abc"},
		"declared":   {declared: "me", want: "me"},
	} {
		t.Run(name, func(t *testing.T) {
			testsupport.RequirePOSIX(t)
			dir := t.TempDir()
			program := filepath.Join(dir, "plugin")
			if err := os.WriteFile(program, []byte(identifyingPlugin), 0o755); err != nil {
				t.Fatal(err)
			}
			var declared domain.Author
			if err := declared.UnmarshalText([]byte(tc.declared)); err != nil {
				t.Fatal(err)
			}
			opener := bootstrap.Opener{Registry: bootstrap.DefaultRegistry(xdg.System()), Clock: app.SystemClock{}, Getenv: noEnv, StateDir: filepath.Join(dir, "state")}
			session, err := opener.Open(context.Background(), config.Config{
				Author:  declared,
				Backend: "sqlite",
				Store:   map[string]string{"path": filepath.Join(dir, "blanc.db")},
				Plugins: []config.Plugin{{Name: "ci", Command: program}},
			}, discard)
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			list, err := session.Services.Lists.Create(context.Background(), "Work", "")
			if err != nil {
				t.Fatal(err)
			}
			if got := list.CreatedBy.String(); got != tc.want {
				t.Errorf("created_by = %q, want %q", got, tc.want)
			}
		})
	}
}
