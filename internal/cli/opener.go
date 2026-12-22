package cli

import (
	"context"
	"errors"
	"io"

	"github.com/zion-off/blanc/internal/bootstrap"
	"github.com/zion-off/blanc/internal/config"
	"github.com/zion-off/blanc/internal/logging"
	"github.com/zion-off/blanc/internal/plugins"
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

func (o ConfigOpener) EnablePlugins(global Global, names []string) (config.PluginEdit, error) {
	return config.EnablePlugins(o.userConfigPath(global), names)
}

func (o ConfigOpener) DisablePlugins(global Global, names []string) (config.PluginEdit, error) {
	return config.DisablePlugins(o.userConfigPath(global), names)
}

func (o ConfigOpener) userConfigPath(global Global) string {
	return config.UserPath(o.Sources(global.Overrides()).Dirs)
}

func (o ConfigOpener) Open(ctx context.Context, req OpenRequest) (Runtime, io.Closer, error) {
	cfg, err := o.Load(req.Global)
	if err != nil {
		return Runtime{}, nil, err
	}
	writeWarnings(o.Stderr, cfg.Warnings)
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
	if req.Sweep == SweepOnOpen {
		sess.StartSweep(ctx)
	}
	closer := closerFunc(func() error { return errors.Join(sess.Close(), logFile.Close()) })
	return Runtime{Services: sess.Services, Log: log, Config: cfg}, closer, nil
}

func (o ConfigOpener) Plugins(ctx context.Context, cfg config.Config) []PluginStatus {
	if len(cfg.Plugins) == 0 {
		return nil
	}
	log, logFile := logging.New(logging.Options{File: cfg.LogFile, Level: cfg.LogLevel, Warn: o.Stderr})
	defer logFile.Close()
	return pluginStatuses(o.Opener.Plugins(ctx, cfg, log))
}

func pluginStatuses(statuses []plugins.Status) []PluginStatus {
	converted := make([]PluginStatus, len(statuses))
	for i, s := range statuses {
		converted[i] = PluginStatus{
			Name: s.Name, Path: s.Path, Timeout: s.Timeout, MenuTimeout: s.MenuTimeout, CheckTimeout: s.CheckTimeout, Version: s.Version,
			ProtocolVersion: s.ProtocolVersion, Subscribe: s.Subscribe, Check: s.Check, Identify: s.Identify, Problem: s.Problem,
		}
	}
	return converted
}

type closerFunc func() error

func (f closerFunc) Close() error { return f() }
