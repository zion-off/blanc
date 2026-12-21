package main

import (
	"context"
	"log/slog"
	"path/filepath"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/store"
)

const (
	optionScratchDir = "scratch_dir"
	scratchFileName  = "blanc.db"
)

func withScratchDir(next store.Factory) store.Factory {
	return func(ctx context.Context, spec store.Spec, log *slog.Logger) (app.Store, error) {
		opts := spec.Options
		dir := opts[optionScratchDir]
		if dir == "" || opts[store.OptionPath] != "" {
			return next(ctx, spec, log)
		}
		resolved := make(store.Options, len(opts)+1)
		for k, v := range opts {
			resolved[k] = v
		}
		resolved[store.OptionPath] = filepath.Join(dir, scratchFileName)
		log.Info("using scratch directory for data", "path", resolved[store.OptionPath])
		spec.Options = resolved
		return next(ctx, spec, log)
	}
}
