package external

import (
	"context"
	"errors"

	"github.com/zion-off/blanc/internal/domain"
)

var errRetentionPending = errors.New("external store: retention is not implemented yet")

type retentionClient struct{}

func (retentionClient) Get(context.Context) (domain.RetentionSettings, error) {
	return domain.RetentionSettings{}, errRetentionPending
}

func (retentionClient) Set(context.Context, domain.RetentionPatch) (domain.RetentionSettings, error) {
	return domain.RetentionSettings{}, errRetentionPending
}

func (retentionClient) Sweep(context.Context, domain.Sweep) (domain.SweepResult, error) {
	return domain.SweepResult{}, errRetentionPending
}
