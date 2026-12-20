package external

import (
	"context"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store/external/wire"
)

type statusClient struct {
	sup *supervisor
}

func (r *statusClient) Create(ctx context.Context, status domain.Status) (domain.Status, error) {
	res, err := write[wire.StatusResult](ctx, r.sup, wire.MethodStatusesCreate, wire.StatusParams{Status: wire.StatusFromDomain(status)})
	return res.Status.ToDomain(), err
}

func (r *statusClient) Get(ctx context.Context, key string) (domain.Status, error) {
	res, err := read[wire.StatusResult](ctx, r.sup, wire.MethodStatusesGet, wire.KeyParams{Key: key})
	return res.Status.ToDomain(), err
}

func (r *statusClient) All(ctx context.Context) ([]domain.Status, error) {
	res, err := read[wire.StatusesResult](ctx, r.sup, wire.MethodStatusesAll, nil)
	if err != nil {
		return nil, err
	}
	statuses := make([]domain.Status, len(res.Statuses))
	for i, s := range res.Statuses {
		statuses[i] = s.ToDomain()
	}
	return statuses, nil
}

func (r *statusClient) Delete(ctx context.Context, key string) error {
	_, err := write[wire.Empty](ctx, r.sup, wire.MethodStatusesDelete, wire.KeyParams{Key: key})
	return err
}
