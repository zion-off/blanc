package external

import (
	"context"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store/external/wire"
)

type retentionClient struct {
	sup *supervisor
}

func (r *retentionClient) Get(ctx context.Context) (domain.RetentionSettings, error) {
	res, err := read[wire.Retention](ctx, r.sup, wire.MethodRetentionGet, nil)
	return res.ToDomain(), err
}

func (r *retentionClient) Set(ctx context.Context, p domain.RetentionPatch) (domain.RetentionSettings, error) {
	res, err := write[wire.Retention](ctx, r.sup, wire.MethodRetentionSet, wire.RetentionPatchFromDomain(p))
	return res.ToDomain(), err
}

func (r *retentionClient) Sweep(ctx context.Context, s domain.Sweep) (domain.SweepResult, error) {
	res, err := write[wire.SweepResult](ctx, r.sup, wire.MethodListsSweep, wire.SweepFromDomain(s))
	return res.ToDomain(), err
}
