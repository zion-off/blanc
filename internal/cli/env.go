package cli

import (
	"context"
	"io"
	"log/slog"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/config"
)

type Env struct {
	Stdin     io.Reader
	Stdout    io.Writer
	Stderr    io.Writer
	StdinTTY  bool
	StdoutTTY bool
	StderrTTY bool
	Getenv    func(string) string
}

type Runtime struct {
	Services *app.Services
	Log      *slog.Logger
	Config   config.Config
}

type KeyBinding struct {
	Action      string
	Description string
	Keys        []string
	Overridden  bool
}

type KeyCatalog interface {
	Bindings(overrides map[string][]string) []KeyBinding
}

type ConfigLoader interface {
	Load(global Global) (config.Config, error)
}

type PluginStatus struct {
	Name            string
	Path            string
	Timeout         time.Duration
	MenuTimeout     time.Duration
	Version         string
	ProtocolVersion int
	Subscribe       []string
	Problem         string
}

type PluginCatalog interface {
	Plugins(ctx context.Context, cfg config.Config) []PluginStatus
}

type OpenRequest struct {
	Global     Global
	MirrorLogs bool
}

type ServiceOpener interface {
	Open(ctx context.Context, req OpenRequest) (Runtime, io.Closer, error)
}

type TUILauncher interface {
	Launch(ctx context.Context, rt Runtime, view ViewSpec) error
}

type Deps struct {
	Env      Env
	Opener   ServiceOpener
	Config   ConfigLoader
	Plugins  PluginCatalog
	Keys     KeyCatalog
	TUI      TUILauncher
	Registry *Registry
	Version  string
}
