package main

import (
	"context"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/zion-off/blanc/plugins/claude-code/internal/verb"
)

var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer) int {
	log := slog.New(slog.NewJSONHandler(errOut, &slog.HandlerOptions{Level: slog.LevelInfo}))
	router := verb.NewRouter(log, map[string]verb.Verb{
		"describe": verb.NewDescribe(version),
	})
	if err := router.Dispatch(ctx, args, in, out); err != nil {
		log.Error("call failed", "args", args, "error", err)
		return 1
	}
	return 0
}
