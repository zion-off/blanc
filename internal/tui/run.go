package tui

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/app"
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
	stopRetention := keepRetention(ctx, svc.Retention)
	defer stopRetention()

	menus, closeMenus := context.WithCancel(ctx)
	model := newModel(appDeps{
		ctx: ctx, menus: menus, services: svc, log: log, now: time.Now,
		keys: newKeymap(cfg.keyOverrides, log), theme: cfg.theme,
		corners: cfg.corners, colors: cfg.colors, view: cfg.view, prefs: cfg.prefs, activity: cfg.activity,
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

// keepRetention applies the store's retention rules while the view is open.
// The function it returns stops them and waits, so the store is never closed
// under a sweep.
func keepRetention(ctx context.Context, retention RetentionService) (stop func()) {
	if retention == nil {
		return func() {}
	}
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		retention.Keep(ctx)
	}()
	return func() {
		cancel()
		<-done
	}
}
