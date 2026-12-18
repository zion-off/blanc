package server

import (
	"context"
	"encoding/json"

	"github.com/zion-off/blanc/internal/store/external/wire"
)

type handler func(ctx context.Context, params json.RawMessage) (any, error)

type table map[string]handler

func merge(tables ...table) table {
	merged := table{}
	for _, t := range tables {
		for method, h := range t {
			merged[method] = h
		}
	}
	return merged
}

func handle[P, R any](fn func(ctx context.Context, params P) (R, error)) handler {
	return func(ctx context.Context, raw json.RawMessage) (any, error) {
		var params P
		if err := wire.DecodeParams(raw, &params); err != nil {
			return nil, err
		}
		return fn(ctx, params)
	}
}

func handleVoid[P any](fn func(ctx context.Context, params P) error) handler {
	return handle(func(ctx context.Context, params P) (any, error) {
		return nil, fn(ctx, params)
	})
}
