package external

import (
	"context"
	"log/slog"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store"
)

const commandPrefix = "blanc-store-"

func Resolver(lookPath func(string) (string, error)) store.Resolver {
	return func(backend string, opts store.Options) (store.Factory, error) {
		explicit := opts[OptionCommand]
		if explicit == "" && !store.IsBareName(backend) {
			return nil, domain.Invalid("backend %q is not a bare name; backends are looked up on PATH as %s<name>, so use a name without a path separator or set store.<name>.command in the user config", backend, commandPrefix)
		}
		name := explicit
		if name == "" {
			name = commandPrefix + backend
		}
		path, err := lookPath(name)
		if err != nil {
			if explicit != "" {
				return nil, domain.Invalid("backend %q: command %q cannot be run (%v); fix store.%s.command", backend, explicit, err, backend)
			}
			return nil, domain.Invalid("unknown backend %q: not built in and %q was not found on PATH; install it or set store.%s.command (BLANC_STORE_COMMAND)", backend, name, backend)
		}
		return Factory(path), nil
	}
}

func Factory(command string) store.Factory {
	return func(ctx context.Context, spec store.Spec, log *slog.Logger) (app.Store, error) {
		cfg, err := ConfigFromOptions(spec.Options)
		if err != nil {
			return nil, err
		}
		cfg.Builtins = spec.Builtins
		st, err := Spawn(ctx, command, cfg, log)
		if err != nil {
			return nil, err
		}
		return st, nil
	}
}
