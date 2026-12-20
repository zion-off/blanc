package main

import (
	"context"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"golang.org/x/term"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/bootstrap"
	"github.com/zion-off/blanc/internal/cli"
	"github.com/zion-off/blanc/internal/config"
	"github.com/zion-off/blanc/internal/plugindist"
	"github.com/zion-off/blanc/internal/selfupdate"
	"github.com/zion-off/blanc/internal/uistate"
	"github.com/zion-off/blanc/internal/xdg"
)

var version = "dev"

func main() {
	os.Exit(run())
}

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return cli.Run(ctx, newDeps(systemEnv(), xdg.System(), os.Stderr), os.Args[1:])
}

func newDeps(env cli.Env, dirs xdg.Dirs, stderr io.Writer) cli.Deps {
	opener := newOpener(dirs, stderr)
	return cli.Deps{
		Env:      env,
		Opener:   opener,
		Config:   opener,
		Plugins:  opener,
		Keys:     tuiKeys{},
		TUI:      tuiLauncher{stderr: stderr, prefs: uistate.NewFile(filepath.Join(dirs.StateHome(), "blanc", "tui.json"))},
		Registry: cli.DefaultRegistry(),
		Version:  version,

		PluginRepo:   pluginRepo(dirs),
		ConfigEditor: opener,
		Updater: func(env cli.Env, log *slog.Logger) cli.Updater {
			return selfupdate.New(selfupdate.Options{Getenv: env.Getenv, Stdout: env.Stdout, Stderr: env.Stderr}, log)
		},
	}
}

func newOpener(dirs xdg.Dirs, stderr io.Writer) cli.ConfigOpener {
	return cli.ConfigOpener{
		Sources: configSources,
		Opener: bootstrap.Opener{
			Registry: bootstrap.DefaultRegistry(dirs),
			Clock:    app.SystemClock{},
			StateDir: filepath.Join(dirs.StateHome(), "blanc"),
		},
		Stderr: stderr,
	}
}

func pluginRepo(dirs xdg.Dirs) cli.PluginRepoFactory {
	originsPath := filepath.Join(dirs.StateHome(), "blanc", "plugin-sources.json")
	return func(env cli.Env, log *slog.Logger) cli.PluginRepo {
		return plugindist.NewRepo(plugindist.EndpointFrom(env.Getenv, log), originsPath, log)
	}
}

func configSources(overrides config.Overrides) config.Sources {
	src := config.System(overrides)
	src.KeyActions = tuiKeys{}.Actions()
	return src
}

func systemEnv() cli.Env {
	return cli.Env{
		Stdin:     os.Stdin,
		Stdout:    os.Stdout,
		Stderr:    os.Stderr,
		StdinTTY:  term.IsTerminal(int(os.Stdin.Fd())),
		StdoutTTY: term.IsTerminal(int(os.Stdout.Fd())),
		StderrTTY: term.IsTerminal(int(os.Stderr.Fd())),
		Getenv:    os.Getenv,
		Home:      os.UserHomeDir,
	}
}
