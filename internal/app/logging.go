package app

import (
	"context"
	"errors"
	"log/slog"

	"github.com/zion-off/blanc/internal/domain"
)

func componentLogger(log *slog.Logger, component string, rec Recorder) *slog.Logger {
	return slog.New(authorLog{Handler: log.Handler(), authors: rec.authors}).With("component", component)
}

func metaAttrs(p domain.MetaPatch) []any {
	var attrs []any
	if len(p.Set) > 0 {
		attrs = append(attrs, "meta_set", p.Set.Keys())
	}
	if len(p.Unset) > 0 {
		attrs = append(attrs, "meta_unset", p.Unset)
	}
	return attrs
}

func failed(ctx context.Context, log *slog.Logger, op string, err error, attrs ...any) error {
	log.Log(ctx, failureLevel(err), op+" failed", append(attrs, "error", err)...)
	return err
}

func failureLevel(err error) slog.Level {
	var refused *RefusedError
	switch {
	case errors.Is(err, context.Canceled):
		return slog.LevelInfo
	case errors.Is(err, domain.ErrNotFound), errors.Is(err, domain.ErrInvalid),
		errors.Is(err, domain.ErrAlreadyExists), errors.Is(err, domain.ErrInUse),
		errors.Is(err, domain.ErrConflict), errors.As(err, &refused):
		return slog.LevelWarn
	}
	return slog.LevelError
}
