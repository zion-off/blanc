package terminal_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/zion-off/blanc/plugins/claude-code/internal/config"
	"github.com/zion-off/blanc/plugins/claude-code/internal/execx"
	"github.com/zion-off/blanc/plugins/claude-code/internal/session"
	"github.com/zion-off/blanc/plugins/claude-code/internal/terminal"
)

type fakeRunner struct {
	commands []execx.Command
	results  map[string]execx.Result
	fail     map[string]error
}

func (f *fakeRunner) Run(_ context.Context, cmd execx.Command) (execx.Result, error) {
	f.commands = append(f.commands, cmd)
	key := cmd.Name
	if len(cmd.Args) > 0 {
		key += " " + cmd.Args[0]
	}
	if err, ok := f.fail[key]; ok {
		return execx.Result{}, err
	}
	return f.results[key], nil
}

func (f *fakeRunner) args(i int) []string { return f.commands[i].Args }

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func env(vars map[string]string) func(string) string { return func(k string) string { return vars[k] } }

func prompt(text string) terminal.Prompt {
	return func(string) (string, error) { return text, nil }
}

var claude = terminal.Claude{Bin: "claude", Args: []string{"--permission-mode", "plan"}}

func TestTmux_StartOpensAWindowInTheCurrentSessionRunningClaude(t *testing.T) {
	runner := &fakeRunner{results: map[string]execx.Result{"tmux display-message": {Stdout: []byte("work\n")}}}
	tmux := terminal.NewTmux(terminal.TmuxOptions{}, claude, runner, env(map[string]string{"TMUX_PANE": "%5"}), quiet())
	started, err := tmux.Start(context.Background(), terminal.StartSpec{SessionID: "uuid-1", Name: "Fix\nthe bug", Cwd: "/w/app", Prompt: prompt("do it")})
	if err != nil {
		t.Fatal(err)
	}
	if want := (terminal.Started{SessionID: "uuid-1", PromptDelivered: true}); started != want {
		t.Errorf("started = %+v", started)
	}
	if got := runner.args(0); !reflect.DeepEqual(got, []string{"display-message", "-p", "-t", "%5", "#{session_name}"}) {
		t.Errorf("session lookup = %v", got)
	}
	want := []string{"new-window", "-d", "-t", "work:", "-n", "Fix the bug", "-c", "/w/app", "--",
		"claude", "--permission-mode", "plan", "--session-id", "uuid-1", "--name", "Fix\nthe bug", "--", "do it"}
	if got := runner.args(1); !reflect.DeepEqual(got, want) {
		t.Errorf("new-window = %q\nwant       %q", got, want)
	}
}

func TestTmux_AConfiguredSessionMustExist(t *testing.T) {
	runner := &fakeRunner{fail: map[string]error{"tmux has-session": errors.New("can't find session")}}
	tmux := terminal.NewTmux(terminal.TmuxOptions{Session: "gone"}, claude, runner, env(nil), quiet())
	_, err := tmux.Start(context.Background(), terminal.StartSpec{SessionID: "u", Name: "n", Prompt: prompt("p")})
	if !errors.Is(err, terminal.ErrUnavailable) {
		t.Errorf("error = %v", err)
	}
	if len(runner.commands) != 1 {
		t.Errorf("commands = %+v", runner.commands)
	}
}

func TestTmux_OutsideTmuxWithoutASessionIsUnavailable(t *testing.T) {
	tmux := terminal.NewTmux(terminal.TmuxOptions{}, claude, &fakeRunner{}, env(nil), quiet())
	if _, err := tmux.Start(context.Background(), terminal.StartSpec{}); !errors.Is(err, terminal.ErrUnavailable) {
		t.Errorf("error = %v", err)
	}
}

func TestTmux_ExtraArgumentsPrecedeEveryTmuxCommand(t *testing.T) {
	runner := &fakeRunner{}
	tmux := terminal.NewTmux(terminal.TmuxOptions{Bin: "/opt/tmux", Args: []string{"-L", "side"}, Session: "s"}, claude, runner, env(nil), quiet())
	if err := tmux.Resume(context.Background(), terminal.ResumeSpec{SessionID: "uuid-2"}); err != nil {
		t.Fatal(err)
	}
	if runner.commands[0].Name != "/opt/tmux" || !reflect.DeepEqual(runner.args(0)[:2], []string{"-L", "side"}) {
		t.Errorf("commands = %+v", runner.commands)
	}
	last := runner.args(1)
	if got := last[len(last)-3:]; !reflect.DeepEqual(got, []string{"plan", "--resume", "uuid-2"}) {
		t.Errorf("resume command = %q", last)
	}
}

func TestTmux_FocusSelectsTheWindowAndPaneThenSwitchesTheClient(t *testing.T) {
	runner := &fakeRunner{}
	tmux := terminal.NewTmux(terminal.TmuxOptions{}, claude, runner, env(nil), quiet())
	if err := tmux.Focus(context.Background(), session.Session{ID: "abc", Tmux: "work:@632.%651"}); err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"select-window", "-t", "@632"}, {"select-pane", "-t", "%651"}, {"switch-client", "-t", "work"}}
	for i, w := range want {
		if got := runner.args(i); !reflect.DeepEqual(got, w) {
			t.Errorf("command %d = %v, want %v", i, got, w)
		}
	}
}

func TestTmux_FocusNeedsATmuxTarget(t *testing.T) {
	tmux := terminal.NewTmux(terminal.TmuxOptions{}, claude, &fakeRunner{}, env(nil), quiet())
	if err := tmux.Focus(context.Background(), session.Session{ID: "abc"}); !errors.Is(err, terminal.ErrUnsupported) {
		t.Errorf("error = %v", err)
	}
}

type fakeResolver struct {
	found    session.Session
	notFound int
	err      error
	calls    int
	prefix   string
}

func (f *fakeResolver) FindByPrefix(prefix string) (session.Session, error) {
	f.calls++
	f.prefix = prefix
	if f.err != nil {
		return session.Session{}, f.err
	}
	if f.calls <= f.notFound {
		return session.Session{}, session.ErrNotFound
	}
	return f.found, nil
}

var fastPolling = terminal.Polling{Interval: time.Millisecond, Timeout: 50 * time.Millisecond}

func background(runner execx.Runner, resolver terminal.Resolver) *terminal.Background {
	environ := func() []string {
		return []string{"PATH=/bin", "BLANC_AUTHOR=plugin:claude", "BLANC_IN_HOOK=1", "BLANC_BACKEND=sqlite"}
	}
	return terminal.NewBackground(claude, runner, environ, resolver, fastPolling, quiet())
}

func TestBackground_StartsAnIdleSessionAndReportsTheIdClaudeChose(t *testing.T) {
	runner := &fakeRunner{results: map[string]execx.Result{"claude --permission-mode": {Stdout: []byte("backgrounded · 62b4d509 · n\n  claude attach 62b4d509\n")}}}
	resolver := &fakeResolver{found: session.Session{ID: "62b4d509-d3e2-4ca1-b408-3b72da56e269"}, notFound: 2}
	started, err := background(runner, resolver).Start(context.Background(), terminal.StartSpec{SessionID: "ignored", Name: "n", Cwd: "/w", Prompt: prompt("p")})
	if err != nil {
		t.Fatal(err)
	}
	if want := (terminal.Started{SessionID: "62b4d509-d3e2-4ca1-b408-3b72da56e269"}); started != want {
		t.Errorf("started = %+v", started)
	}
	if resolver.prefix != "62b4d509" || resolver.calls != 3 {
		t.Errorf("resolver asked %d times for %q", resolver.calls, resolver.prefix)
	}
	cmd := runner.commands[0]
	wantArgs := []string{"--permission-mode", "plan", "--bg", "--name", "n"}
	if cmd.Name != "claude" || !reflect.DeepEqual(cmd.Args, wantArgs) || cmd.Dir != "/w" {
		t.Errorf("command = %+v", cmd)
	}
	if !reflect.DeepEqual(cmd.Env, []string{"PATH=/bin", "BLANC_BACKEND=sqlite"}) {
		t.Errorf("env = %v", cmd.Env)
	}
}

func TestBackground_FailsWhenClaudePrintsNoId(t *testing.T) {
	runner := &fakeRunner{results: map[string]execx.Result{"claude --permission-mode": {Stdout: []byte("something else")}}}
	if _, err := background(runner, &fakeResolver{}).Start(context.Background(), terminal.StartSpec{Name: "n"}); err == nil {
		t.Error("expected an error")
	}
}

func TestBackground_GivesUpWhenTheSessionNeverRegisters(t *testing.T) {
	runner := &fakeRunner{results: map[string]execx.Result{"claude --permission-mode": {Stdout: []byte("backgrounded · 62b4d509 · n")}}}
	resolver := &fakeResolver{notFound: 1 << 30}
	_, err := background(runner, resolver).Start(context.Background(), terminal.StartSpec{Name: "n"})
	if !errors.Is(err, session.ErrNotFound) {
		t.Errorf("error = %v", err)
	}
}

func TestBackground_AFailedCommandIsReported(t *testing.T) {
	runner := &fakeRunner{fail: map[string]error{"claude --permission-mode": errors.New("not installed")}}
	if _, err := background(runner, &fakeResolver{}).Start(context.Background(), terminal.StartSpec{Name: "n"}); err == nil {
		t.Error("expected an error")
	}
}

func TestBackground_ResumeRunsTheSessionInTheBackground(t *testing.T) {
	runner := &fakeRunner{}
	if err := background(runner, &fakeResolver{}).Resume(context.Background(), terminal.ResumeSpec{SessionID: "uuid-9", Cwd: "/w"}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"--permission-mode", "plan", "--bg", "--resume", "uuid-9"}; !reflect.DeepEqual(runner.commands[0].Args, want) {
		t.Errorf("args = %v", runner.commands[0].Args)
	}
}

func loadConfig(t *testing.T, body string) config.Config {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadFile(dir)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func providers(runner execx.Runner, vars map[string]string) []terminal.Provider {
	environ := func() []string { return nil }
	resolver := &fakeResolver{found: session.Session{ID: "62b4d509-aaaa"}}
	return []terminal.Provider{
		terminal.TmuxProvider(claude, runner, env(vars), quiet()),
		terminal.BackgroundProvider(claude, runner, environ, resolver, fastPolling, quiet()),
	}
}

func TestSelect_FallsBackWhenThePreferredTerminalIsUnavailable(t *testing.T) {
	runner := &fakeRunner{}
	runner.results = map[string]execx.Result{"claude --permission-mode": {Stdout: []byte("backgrounded · 62b4d509 · n")}}
	selected, err := terminal.Select(loadConfig(t, ""), providers(runner, nil), quiet())
	if err != nil {
		t.Fatal(err)
	}
	started, err := selected.Start(context.Background(), terminal.StartSpec{SessionID: "u", Name: "n", Prompt: prompt("p")})
	if err != nil || started.SessionID != "62b4d509-aaaa" {
		t.Fatalf("started = %+v, %v", started, err)
	}
	if len(runner.commands) != 1 || runner.commands[0].Name != "claude" {
		t.Errorf("commands = %+v", runner.commands)
	}
}

func TestSelect_UsesThePreferredTerminalWhenItWorks(t *testing.T) {
	runner := &fakeRunner{results: map[string]execx.Result{"tmux display-message": {Stdout: []byte("s")}}}
	selected, err := terminal.Select(loadConfig(t, ""), providers(runner, map[string]string{"TMUX_PANE": "%1"}), quiet())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := selected.Start(context.Background(), terminal.StartSpec{SessionID: "u", Name: "n", Prompt: prompt("p")}); err != nil {
		t.Fatal(err)
	}
	if runner.commands[len(runner.commands)-1].Name != "tmux" {
		t.Errorf("commands = %+v", runner.commands)
	}
}

func TestSelect_ATerminalCanBeAddedWithoutTouchingTheOthers(t *testing.T) {
	runner := &fakeRunner{}
	var opened []string
	custom := terminal.Provider{Name: "ghostty", New: func(section config.Section) (terminal.Terminal, error) {
		var opts struct {
			Command string `toml:"command"`
		}
		if err := section.Decode(&opts); err != nil {
			return nil, err
		}
		opened = append(opened, opts.Command)
		return terminal.NewBackground(claude, runner, func() []string { return nil }, &fakeResolver{}, fastPolling, quiet()), nil
	}}
	cfg := loadConfig(t, "[terminal]\nuse = \"ghostty\"\n[terminals.ghostty]\ncommand = \"ghostty\"\n")
	if _, err := terminal.Select(cfg, append(providers(runner, nil), custom), quiet()); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(opened, []string{"ghostty"}) {
		t.Errorf("custom options = %v", opened)
	}
	if err := cfg.Unknown(); err != nil {
		t.Errorf("unknown keys = %v", err)
	}
}

func TestSelect_AnUnknownTerminalNameListsTheKnownOnes(t *testing.T) {
	_, err := terminal.Select(loadConfig(t, "[terminal]\nuse = \"kitty\"\n"), providers(&fakeRunner{}, nil), quiet())
	if err == nil || !strings.Contains(err.Error(), "terminal.use") || !strings.Contains(err.Error(), "background, tmux") {
		t.Errorf("error = %v", err)
	}
}

func TestSelect_AWrongTerminalOptionNamesTheTable(t *testing.T) {
	_, err := terminal.Select(loadConfig(t, "[terminals.tmux]\nsession = 3\n"), providers(&fakeRunner{}, nil), quiet())
	if err == nil || !strings.Contains(err.Error(), "terminals.tmux") {
		t.Errorf("error = %v", err)
	}
}

func TestSelected_FocusUsesTheFirstTerminalThatCanSwitch(t *testing.T) {
	runner := &fakeRunner{}
	selected, err := terminal.Select(loadConfig(t, ""), providers(runner, nil), quiet())
	if err != nil {
		t.Fatal(err)
	}
	if err := selected.Focus(context.Background(), session.Session{ID: "abc", Tmux: "work:@1.%2"}); err != nil {
		t.Fatal(err)
	}
	if len(runner.commands) != 3 || runner.args(0)[0] != "select-window" {
		t.Errorf("commands = %+v", runner.commands)
	}
}

func TestSelected_FocusIsUnsupportedWhenNoTerminalCanSwitch(t *testing.T) {
	selected, err := terminal.Select(loadConfig(t, "[terminal]\nuse = \"background\"\nfallback = \"\"\n"), providers(&fakeRunner{}, nil), quiet())
	if err != nil {
		t.Fatal(err)
	}
	if err := selected.Focus(context.Background(), session.Session{ID: "abc", Tmux: "work:@1.%2"}); !errors.Is(err, terminal.ErrUnsupported) {
		t.Errorf("error = %v", err)
	}
}

func TestTmux_APromptThatCannotBeBuiltOpensNoWindow(t *testing.T) {
	runner := &fakeRunner{}
	tmux := terminal.NewTmux(terminal.TmuxOptions{Session: "s"}, claude, runner, env(nil), quiet())
	failing := func(string) (string, error) { return "", errors.New("template") }
	if _, err := tmux.Start(context.Background(), terminal.StartSpec{SessionID: "u", Name: "n", Prompt: failing}); err == nil {
		t.Error("expected an error")
	}
	for _, cmd := range runner.commands {
		if cmd.Args[0] == "new-window" {
			t.Errorf("a window was opened: %v", cmd.Args)
		}
	}
}
