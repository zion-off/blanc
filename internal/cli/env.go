package cli

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/config"
	"github.com/zion-off/blanc/internal/plugindist"
	"github.com/zion-off/blanc/internal/selfupdate"
)

type Env struct {
	Stdin     io.Reader
	Stdout    io.Writer
	Stderr    io.Writer
	StdinTTY  bool
	StdoutTTY bool
	StderrTTY bool
	Getenv    func(string) string
	Home      func() (string, error)
}

var errNoHome = errors.New("home directory is not known")

func (e Env) home() (string, error) {
	if e.Home == nil {
		return "", errNoHome
	}
	home, err := e.Home()
	if err == nil && home == "" {
		err = errNoHome
	}
	return home, err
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
	CheckTimeout    time.Duration
	Version         string
	ProtocolVersion int
	Subscribe       []string
	Check           []string
	Identify        bool
	Problem         string
}

type PluginCatalog interface {
	Plugins(ctx context.Context, cfg config.Config) []PluginStatus
}

type PluginRepo interface {
	Entries(ctx context.Context, repo, dir string) (plugindist.Listing, error)
	Install(ctx context.Context, plugin plugindist.Plugin, dir string) (string, error)
	Origins() (map[string]string, error)
	Remember(name, repo string) error
}

type ConfigEditor interface {
	EnablePlugins(global Global, names []string) (config.PluginEdit, error)
	DisablePlugins(global Global, names []string) (config.PluginEdit, error)
}

type PluginRepoFactory func(env Env, log *slog.Logger) PluginRepo

type Updater interface {
	Update(ctx context.Context, req selfupdate.Request) error
}

type UpdaterFactory func(env Env, log *slog.Logger) Updater

type OpenRequest struct {
	Global     Global
	MirrorLogs bool
	Sweep      StartupSweep
}

// StartupSweep says whether a session applies the retention settings to
// the store as it opens it.
type StartupSweep int

const (
	SweepOnOpen StartupSweep = iota
	// NoSweepOnOpen leaves the sweep to the next process, for a command
	// that changes what the sweep would do: a sweep started beside it would
	// race its change with the settings and switches as they stood before.
	NoSweepOnOpen
)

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

	PluginRepo   PluginRepoFactory
	ConfigEditor ConfigEditor
	Updater      UpdaterFactory
}
