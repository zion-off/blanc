package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/term"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/bootstrap"
	"github.com/zion-off/blanc/internal/cli"
	"github.com/zion-off/blanc/internal/config"
	"github.com/zion-off/blanc/internal/xdg"
)

var version = "dev"

func main() {
	os.Exit(run())
}

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	opener := cli.ConfigOpener{
		Sources: configSources,
		Opener: bootstrap.Opener{
			Registry: bootstrap.DefaultRegistry(xdg.System()),
			Clock:    app.SystemClock{},
		},
		Stderr: os.Stderr,
	}
	deps := cli.Deps{
		Env:      systemEnv(),
		Opener:   opener,
		Config:   opener,
		Keys:     tuiKeys{},
		TUI:      tuiLauncher{},
		Registry: cli.DefaultRegistry(),
		Version:  version,
	}
	return cli.Run(ctx, deps, os.Args[1:])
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
	}
}
