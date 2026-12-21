package app

import (
	"context"
	"errors"
	"log/slog"

	"github.com/zion-off/blanc/internal/domain"
)

// retryOnConflict writes with the record the caller holds and, if the store
// reports that the record changed since, reads it again and writes once
// more.
func retryOnConflict[R any](ctx context.Context, log *slog.Logger, op string, held R, reread func() (R, error), write func(R) error, attrs ...any) error {
	err := write(held)
	if !errors.Is(err, domain.ErrConflict) {
		return err
	}
	log.DebugContext(ctx, op+" raced a concurrent change; retrying", append(attrs[:len(attrs):len(attrs)], "error", err)...)
	fresh, err := reread()
	if err != nil {
		return err
	}
	return write(fresh)
}
