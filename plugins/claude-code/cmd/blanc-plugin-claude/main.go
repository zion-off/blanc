package main

import (
	"context"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/zion-off/blanc/plugins/claude-code/internal/config"
)

var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	env := config.Environment{Getenv: os.Getenv, Home: os.UserHomeDir}
	code := run(ctx, env, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, env config.Environment, args []string, in io.Reader, out, errOut io.Writer) int {
	log := slog.New(slog.NewJSONHandler(errOut, &slog.HandlerOptions{Level: slog.LevelInfo}))
	router, err := newRouter(log, env)
	if err != nil {
		log.Error("plugin could not start", "error", err)
		return 1
	}
	if err := router.Dispatch(ctx, args, in, out); err != nil {
		log.Error("call failed", "args", args, "error", err)
		return 1
	}
	return 0
}
