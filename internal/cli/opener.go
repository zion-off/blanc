package cli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/zion-off/blanc/internal/bootstrap"
	"github.com/zion-off/blanc/internal/config"
	"github.com/zion-off/blanc/internal/logging"
)

type ConfigOpener struct {
	Sources func(config.Overrides) config.Sources
	Opener  bootstrap.Opener
	Stderr  io.Writer
}

func (o ConfigOpener) Load(global Global) (config.Config, error) {
	src := o.Sources(global.Overrides())
	src.BuiltinStores = o.Opener.Registry.Names()
	return config.Load(src)
}

func (o ConfigOpener) Open(ctx context.Context, req OpenRequest) (Runtime, io.Closer, error) {
	cfg, err := o.Load(req.Global)
	if err != nil {
		return Runtime{}, nil, err
	}
	for _, warning := range cfg.Warnings {
		fmt.Fprintf(o.Stderr, "blanc: warning: %s\n", warning)
	}
	var mirror io.Writer
	if req.MirrorLogs {
		mirror = o.Stderr
	}
	log, logFile := logging.New(logging.Options{File: cfg.LogFile, Level: cfg.LogLevel, Mirror: mirror, Warn: o.Stderr})
	sess, err := o.Opener.Open(ctx, cfg, log)
	if err != nil {
		logFile.Close()
		return Runtime{}, nil, err
	}
	closer := closerFunc(func() error { return errors.Join(sess.Close(), logFile.Close()) })
	return Runtime{Services: sess.Services, Log: log, Config: cfg}, closer, nil
}

type closerFunc func() error

func (f closerFunc) Close() error { return f() }
