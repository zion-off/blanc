package server

import (
	"context"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store/external/wire"
)

func itemHandlers(repo app.ItemRepository) table {
	return table{
		wire.MethodItemsCreate: handle(func(ctx context.Context, p wire.ItemParams) (wire.ItemResult, error) {
			item := p.Item.ToDomain()
			if err := repo.Create(ctx, &item); err != nil {
				return wire.ItemResult{}, err
			}
			return wire.ItemResult{Item: wire.ItemFromDomain(item)}, nil
		}),
		wire.MethodItemsGet: handle(func(ctx context.Context, p wire.IDParams) (wire.ItemResult, error) {
			item, err := repo.Get(ctx, p.ID)
			return wire.ItemResult{Item: wire.ItemFromDomain(item)}, err
		}),
		wire.MethodItemsByList: handle(func(ctx context.Context, p wire.ByListParams) (wire.ItemsResult, error) {
			items, err := repo.ByList(ctx, p.ListID, p.Filter.ToDomain())
			if err != nil {
				return wire.ItemsResult{}, err
			}
			out := wire.ItemsResult{Items: make([]wire.Item, len(items))}
			for i, it := range items {
				out.Items[i] = wire.ItemFromDomain(it)
			}
			return out, nil
		}),
		wire.MethodItemsUpdate: handle(func(ctx context.Context, p wire.ItemUpdateParams) (wire.Empty, error) {
			if p.ExpectedUpdatedAt.IsZero() {
				return wire.Empty{}, domain.Invalid("expected_updated_at is required")
			}
			return wire.Empty{}, repo.Update(ctx, p.Item.ToDomain(), p.ExpectedUpdatedAt.UTC())
		}),
		wire.MethodItemsDelete: handle(func(ctx context.Context, p wire.IDParams) (wire.Empty, error) {
			return wire.Empty{}, repo.Delete(ctx, p.ID)
		}),
	}
}
