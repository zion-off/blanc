package server

import (
	"context"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/store/external/wire"
)

func statusHandlers(repo app.StatusRepository) table {
	return table{
		wire.MethodStatusesCreate: handle(func(ctx context.Context, p wire.StatusParams) (wire.StatusResult, error) {
			status := p.Status.ToDomain()
			if err := repo.Create(ctx, status); err != nil {
				return wire.StatusResult{}, err
			}
			stored, err := repo.Get(ctx, status.Key)
			return wire.StatusResult{Status: wire.StatusFromDomain(stored)}, err
		}),
		wire.MethodStatusesGet: handle(func(ctx context.Context, p wire.KeyParams) (wire.StatusResult, error) {
			status, err := repo.Get(ctx, p.Key)
			return wire.StatusResult{Status: wire.StatusFromDomain(status)}, err
		}),
		wire.MethodStatusesAll: handle(func(ctx context.Context, _ wire.Empty) (wire.StatusesResult, error) {
			statuses, err := repo.All(ctx)
			if err != nil {
				return wire.StatusesResult{}, err
			}
			return wire.StatusesResult{Statuses: wire.StatusesFromDomain(statuses)}, nil
		}),
		wire.MethodStatusesDelete: handle(func(ctx context.Context, p wire.KeyParams) (wire.Empty, error) {
			return wire.Empty{}, repo.Delete(ctx, p.Key)
		}),
	}
}
