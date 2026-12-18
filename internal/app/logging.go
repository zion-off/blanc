package app

import (
	"context"
	"errors"
	"log/slog"

	"github.com/zion-off/blanc/internal/domain"
)

func failed(ctx context.Context, log *slog.Logger, op string, err error, attrs ...any) error {
	level := slog.LevelError
	if errors.Is(err, domain.ErrNotFound) || errors.Is(err, domain.ErrInvalid) ||
		errors.Is(err, domain.ErrAlreadyExists) || errors.Is(err, domain.ErrInUse) {
		level = slog.LevelWarn
	}
	log.Log(ctx, level, op+" failed", append(attrs, "error", err)...)
	return err
}
