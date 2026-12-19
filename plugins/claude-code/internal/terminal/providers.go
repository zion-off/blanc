package terminal

import (
	"log/slog"

	"github.com/zion-off/blanc/plugins/claude-code/internal/config"
	"github.com/zion-off/blanc/plugins/claude-code/internal/execx"
)

func TmuxProvider(claude Claude, runner execx.Runner, getenv func(string) string, log *slog.Logger) Provider {
	return Provider{Name: "tmux", New: func(section config.Section) (Terminal, error) {
		var opts TmuxOptions
		if err := section.Decode(&opts); err != nil {
			return nil, err
		}
		return NewTmux(opts, claude, runner, getenv, log), nil
	}}
}

func BackgroundProvider(claude Claude, runner execx.Runner, environ func() []string, resolve Resolver, polling Polling, log *slog.Logger) Provider {
	return Provider{Name: "background", New: func(section config.Section) (Terminal, error) {
		if err := section.Decode(&struct{}{}); err != nil {
			return nil, err
		}
		return NewBackground(claude, runner, environ, resolve, polling, log), nil
	}}
}
