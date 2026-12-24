package tui

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/background"
)

type ViewSpec struct {
	Name      string
	All       bool
	Lists     []string
	Maximized string
}

type settings struct {
	keyOverrides map[string][]string
	theme        string
	view         ViewSpec
	corners      string
	colors       map[string]map[string]string
	prefs        Preferences
	activity     ActivitySettings
	scroll       AutoScrollSettings
}

type Option func(*settings)

func WithKeyOverrides(keys map[string][]string) Option {
	return func(s *settings) { s.keyOverrides = keys }
}

func WithView(v ViewSpec) Option {
	return func(s *settings) { s.view = v }
}

func WithCorners(name string) Option {
	return func(s *settings) { s.corners = name }
}

func WithColors(overrides map[string]map[string]string) Option {
	return func(s *settings) { s.colors = overrides }
}

func WithPreferences(p Preferences) Option {
	return func(s *settings) { s.prefs = p }
}

func WithAutoScroll(a AutoScrollSettings) Option {
	return func(s *settings) { s.scroll = a }
}

func WithActivity(a ActivitySettings) Option {
	return func(s *settings) { s.activity = a }
}

func WithTheme(name string) Option {
	return func(s *settings) { s.theme = name }
}

func Run(ctx context.Context, svc *app.Services, log *slog.Logger, stderr io.Writer, opts ...Option) error {
	return run(ctx, servicesFrom(svc), log, stderr, opts)
}

func run(ctx context.Context, svc Services, log *slog.Logger, stderr io.Writer, opts []Option, programOpts ...tea.ProgramOption) error {
	var cfg settings
	for _, opt := range opts {
		opt(&cfg)
	}
	log = log.With("component", "tui")
	sweeps := background.Start(ctx, svc.Retention.Keep)
	defer sweeps.Stop(0)

	menus, closeMenus := context.WithCancel(ctx)
	model := newModel(appDeps{
		ctx: ctx, menus: menus, services: svc, log: log, now: time.Now,
		keys: newKeymap(cfg.keyOverrides, log), theme: cfg.theme,
		corners: cfg.corners, colors: cfg.colors, view: cfg.view, prefs: cfg.prefs, activity: cfg.activity, scroll: cfg.scroll,
	})
	defer model.live.close()

	programOpts = append([]tea.ProgramOption{tea.WithContext(ctx)}, programOpts...)
	log.Info("tui started")
	_, err := tea.NewProgram(model, programOpts...).Run()
	closeMenus()
	model.ctl.ops.wait(stderr)
	log.Info("tui stopped")
	if errors.Is(err, tea.ErrProgramKilled) && ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}
