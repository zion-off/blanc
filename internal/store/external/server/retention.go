package server

import (
	"context"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/store/external/wire"
)

func retentionHandlers(repo app.RetentionRepository) table {
	return table{
		wire.MethodListsSweep: handle(func(ctx context.Context, p wire.SweepParams) (wire.SweepResult, error) {
			swept, err := repo.Sweep(ctx, p.ToDomain())
			return wire.SweepResultFromDomain(swept), err
		}),
		wire.MethodRetentionGet: handle(func(ctx context.Context, _ wire.Empty) (wire.Retention, error) {
			settings, err := repo.Get(ctx)
			return wire.RetentionFromDomain(settings), err
		}),
		wire.MethodRetentionSet: handle(func(ctx context.Context, p wire.RetentionSetParams) (wire.Retention, error) {
			settings, err := repo.Set(ctx, p.ToDomain())
			return wire.RetentionFromDomain(settings), err
		}),
	}
}
