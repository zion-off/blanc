package sqlite

import (
	"context"
	"errors"

	"github.com/zion-off/blanc/internal/domain"
)

var errRetentionPending = errors.New("sqlite: retention is not implemented yet")

type retentionRepo struct{}

func (retentionRepo) Get(context.Context) (domain.RetentionSettings, error) {
	return domain.RetentionSettings{}, errRetentionPending
}

func (retentionRepo) Set(context.Context, domain.RetentionPatch) (domain.RetentionSettings, error) {
	return domain.RetentionSettings{}, errRetentionPending
}

func (retentionRepo) Sweep(context.Context, domain.Sweep) (domain.SweepResult, error) {
	return domain.SweepResult{}, errRetentionPending
}
