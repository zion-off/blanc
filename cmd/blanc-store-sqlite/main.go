package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/zion-off/blanc/internal/store/external/server"
	"github.com/zion-off/blanc/internal/store/sqlite"
	"github.com/zion-off/blanc/internal/xdg"
)

const (
	exitOK      = 0
	exitFailure = 1
	exitUsage   = 2
)

var version = "dev"

const usage = `Usage: blanc-store-sqlite [--help] [--version]

Serves blanc's SQLite store over stdio using the blanc store protocol
(newline-delimited JSON-RPC 2.0). It is started by blanc; run directly it
only waits for protocol messages on standard input.

Options are sent by blanc in the initialize request:
  path          database file (default: $XDG_DATA_HOME/blanc/blanc.db)
  scratch_dir   directory for throwaway data; used as <scratch_dir>/blanc.db when
                path is absent (set by blanc-store-check, not by blanc)

Environment:
  BLANC_LOG_LEVEL   debug, info, warn or error (default: info); logs go to stderr

Examples:
  BLANC_BACKEND=sqlite-ext BLANC_STORE_COMMAND=blanc-store-sqlite blanc list ls
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, os.Getenv))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer, getenv func(string) string) int {
	if len(args) > 0 {
		return runFlag(args[0], stdout, stderr)
	}
	log := newLogger(stderr, getenv("BLANC_LOG_LEVEL"))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv := server.Server{Name: sqlite.Name, Open: withScratchDir(sqlite.Factory(xdg.System())), Log: log}
	log.Info("blanc-store-sqlite started", "version", version, "pid", os.Getpid())
	if err := srv.Serve(ctx, stdin, stdout); err != nil {
		fmt.Fprintf(stderr, "blanc-store-sqlite: %v\n", err)
		return exitFailure
	}
	return exitOK
}

func runFlag(arg string, stdout, stderr io.Writer) int {
	switch arg {
	case "--help", "-h", "help":
		fmt.Fprint(stdout, usage)
		return exitOK
	case "--version":
		fmt.Fprintf(stdout, "blanc-store-sqlite %s\n", version)
		return exitOK
	}
	fmt.Fprintf(stderr, "blanc-store-sqlite: unknown option '%s'; try 'blanc-store-sqlite --help'\n", arg)
	return exitUsage
}

func newLogger(w io.Writer, level string) *slog.Logger {
	var l slog.Level
	if err := l.UnmarshalText([]byte(level)); err != nil {
		l = slog.LevelInfo
	}
	return slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: l}))
}
