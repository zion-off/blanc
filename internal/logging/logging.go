package logging

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
)

type Options struct {
	File   string
	Level  slog.Level
	Mirror io.Writer
	Warn   io.Writer
}

func New(opts Options) (*slog.Logger, io.Closer) {
	handlerOpts := &slog.HandlerOptions{Level: opts.Level}
	var handlers []slog.Handler
	var closer io.Closer = nopCloser{}

	file, err := openFile(opts.File)
	if err != nil {
		fmt.Fprintf(opts.Warn, "blanc: warning: logging to file disabled: %v\n", err)
	} else {
		handlers = append(handlers, slog.NewTextHandler(file, handlerOpts))
		closer = file
	}
	if opts.Mirror != nil {
		handlers = append(handlers, slog.NewTextHandler(opts.Mirror, handlerOpts))
	}
	if len(handlers) == 0 {
		return slog.New(slog.NewTextHandler(io.Discard, nil)), closer
	}
	return slog.New(slog.NewMultiHandler(handlers...)).With("pid", os.Getpid()), closer
}

func openFile(path string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	return os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
}

type nopCloser struct{}

func (nopCloser) Close() error { return nil }
