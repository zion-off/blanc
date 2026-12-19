package terminal

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/zion-off/blanc/plugins/claude-code/internal/config"
	"github.com/zion-off/blanc/plugins/claude-code/internal/session"
)

type Provider struct {
	Name string
	New  func(section config.Section) (Terminal, error)
}

func Select(cfg config.Config, providers []Provider, log *slog.Logger) (Selected, error) {
	built := make(map[string]Terminal, len(providers))
	for _, provider := range providers {
		terminal, err := provider.New(cfg.Section(provider.Name))
		if err != nil {
			return Selected{}, err
		}
		built[provider.Name] = terminal
	}
	primary, err := lookup(built, cfg.Terminal.Use)
	if err != nil {
		return Selected{}, fmt.Errorf("terminal.use: %w", err)
	}
	chosen := []Terminal{primary}
	if cfg.Terminal.Fallback != "" && cfg.Terminal.Fallback != cfg.Terminal.Use {
		fallback, err := lookup(built, cfg.Terminal.Fallback)
		if err != nil {
			return Selected{}, fmt.Errorf("terminal.fallback: %w", err)
		}
		chosen = append(chosen, fallback)
	}
	ordered := &ordered{terminals: chosen, log: log}
	return Selected{Starter: ordered, Resumer: ordered, Focuser: ordered}, nil
}

func lookup(built map[string]Terminal, name string) (Terminal, error) {
	if terminal, ok := built[name]; ok {
		return terminal, nil
	}
	names := make([]string, 0, len(built))
	for known := range built {
		names = append(names, known)
	}
	slices.Sort(names)
	return nil, fmt.Errorf("unknown terminal %q, expected one of %s", name, strings.Join(names, ", "))
}

type ordered struct {
	terminals []Terminal
	log       *slog.Logger
}

func (o *ordered) Start(ctx context.Context, spec StartSpec) (Started, error) {
	return firstAvailable(o, func(t Terminal) (Started, error) { return t.Start(ctx, spec) })
}

func (o *ordered) Resume(ctx context.Context, spec ResumeSpec) error {
	_, err := firstAvailable(o, func(t Terminal) (struct{}, error) { return struct{}{}, t.Resume(ctx, spec) })
	return err
}

func (o *ordered) Focus(ctx context.Context, target session.Session) error {
	var err error = ErrUnsupported
	for _, terminal := range o.terminals {
		focuser, ok := terminal.(Focuser)
		if !ok {
			continue
		}
		if err = focuser.Focus(ctx, target); !errors.Is(err, ErrUnavailable) && !errors.Is(err, ErrUnsupported) {
			return err
		}
	}
	return fmt.Errorf("no configured terminal can switch to the session: %w", err)
}

func firstAvailable[T any](o *ordered, try func(Terminal) (T, error)) (T, error) {
	var zero T
	var err error
	for _, terminal := range o.terminals {
		var result T
		if result, err = try(terminal); !errors.Is(err, ErrUnavailable) {
			return result, err
		}
		o.log.Warn("terminal unavailable, trying the next one", "error", err)
	}
	return zero, err
}
