package cli_test

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/bootstrap"
	"github.com/zion-off/blanc/internal/cli"
	"github.com/zion-off/blanc/internal/config"
	"github.com/zion-off/blanc/internal/testsupport"
	"github.com/zion-off/blanc/internal/xdg"
)

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type fakeTUI struct {
	launched int
	runtime  cli.Runtime
	view     cli.ViewSpec
}

func (f *fakeTUI) Launch(ctx context.Context, rt cli.Runtime, view cli.ViewSpec) error {
	f.launched++
	f.runtime = rt
	f.view = view
	return nil
}

type fakeKeys struct{}

func (fakeKeys) Bindings(overrides map[string][]string) []cli.KeyBinding {
	return []cli.KeyBinding{
		{Action: "quit", Description: "leave blanc", Keys: []string{"q", "ctrl+c"}},
		{Action: "down", Description: "move down", Keys: overrides["down"], Overridden: overrides["down"] != nil},
	}
}

type currentStderr struct{ h *harness }

func (c currentStderr) Write(p []byte) (int, error) { return c.h.Err.Write(p) }

type harness struct {
	t       *testing.T
	home    string
	cwd     string
	dbPath  string
	opener  cli.ConfigOpener
	tui     *fakeTUI
	stdin   string
	tty     bool
	ttyIn   bool
	repo    cli.PluginRepo
	updater cli.Updater
	environ map[string]string
	Out     *syncBuffer
	Err     *syncBuffer
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	home := t.TempDir()
	dirs := xdg.Dirs{
		Getenv: func(k string) string {
			switch k {
			case "XDG_CONFIG_HOME":
				return filepath.Join(home, "config")
			case "XDG_DATA_HOME":
				return filepath.Join(home, "data")
			case "XDG_STATE_HOME":
				return filepath.Join(home, "state")
			}
			return ""
		},
		Home: func() (string, error) { return home, nil },
	}
	cwd := filepath.Join(home, "work", "project")
	if err := os.MkdirAll(cwd, 0o755); err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, home: home, cwd: cwd, dbPath: filepath.Join(home, "data", "blanc.db"), tui: &fakeTUI{}}
	h.opener = cli.ConfigOpener{
		Sources: func(o config.Overrides) config.Sources {
			return config.Sources{
				Overrides: o,
				Environ:   []string{"BLANC_STORE_PATH=" + h.dbPath},
				Dirs:      dirs,
				Cwd:       h.cwd,
				ReadFile:  os.ReadFile,
			}
		},
		Opener: bootstrap.Opener{Registry: bootstrap.DefaultRegistry(dirs), Clock: app.SystemClock{}},
		Stderr: currentStderr{h},
	}
	return h
}

func (h *harness) terminal() *harness {
	h.tty, h.ttyIn = true, true
	return h
}

func (h *harness) withStdin(s string) *harness {
	h.stdin = s
	return h
}

func (h *harness) resetIO() *harness {
	h.Out, h.Err = &syncBuffer{}, &syncBuffer{}
	return h
}

func (h *harness) run(args ...string) int {
	return h.resetIO().runCtx(context.Background(), args...)
}

func (h *harness) runCtx(ctx context.Context, args ...string) int {
	env := cli.Env{
		Stdin:     strings.NewReader(h.stdin),
		Stdout:    h.Out,
		Stderr:    h.Err,
		StdinTTY:  h.ttyIn,
		StdoutTTY: h.tty,
		Getenv:    func(key string) string { return h.environ[key] },
		Home:      func() (string, error) { return h.home, nil },
	}
	deps := cli.Deps{
		Env: env, Opener: h.opener, Config: h.opener, Plugins: h.opener, Keys: fakeKeys{}, TUI: h.tui,
		Registry: cli.DefaultRegistry(), Version: "1.2.3",
		PluginRepo:   func(cli.Env, *slog.Logger) cli.PluginRepo { return h.repo },
		ConfigEditor: h.opener,
		Updater:      func(cli.Env, *slog.Logger) cli.Updater { return h.updater },
	}
	return cli.Run(ctx, deps, args)
}

func (h *harness) must(args ...string) string {
	h.t.Helper()
	if code := h.run(args...); code != cli.ExitOK {
		h.t.Fatalf("blanc %s: exit %d\nstdout: %s\nstderr: %s", strings.Join(args, " "), code, h.Out, h.Err)
	}
	return h.Out.String()
}

func (h *harness) expectExit(want int, args ...string) {
	h.t.Helper()
	if code := h.run(args...); code != want {
		h.t.Fatalf("blanc %s: exit %d, want %d\nstdout: %s\nstderr: %s", strings.Join(args, " "), code, want, h.Out, h.Err)
	}
}

func (h *harness) writeFile(path, content string) {
	h.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) installPlugin(name, program string) string {
	h.t.Helper()
	path := testsupport.InstallPlugin(h.t, h.t.TempDir(), name, program)
	return "\n[plugin." + name + "]\ncommand = \"" + path + "\"\n"
}

func (h *harness) userConfig(content string) string {
	path := filepath.Join(h.home, "config", "blanc", "config.toml")
	h.writeFile(path, content)
	return path
}

func (h *harness) projectConfig(content string) string {
	path := filepath.Join(h.cwd, ".blanc", "config.toml")
	h.writeFile(path, content)
	return path
}
