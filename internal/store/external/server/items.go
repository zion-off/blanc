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
		wire.MethodItemsGet: handle(func(ctx context.Context, p wire.IDsParams) (wire.ItemsResult, error) {
			items, err := repo.Get(ctx, p.IDs)
			return wire.ItemsResult{Items: wire.ItemsFromDomain(items)}, err
		}),
		wire.MethodItemsByLists: handle(func(ctx context.Context, p wire.ByListsParams) (wire.ByListsResult, error) {
			lists, err := repo.ByLists(ctx, p.Scope.ToDomain(), p.Filter.ToDomain())
			return wire.ByListsResult{Lists: wire.ListItemsFromDomain(lists)}, err
		}),
		wire.MethodItemsUpdate: handleVoid(func(ctx context.Context, p wire.ItemUpdateParams) error {
			if p.ExpectedUpdatedAt.IsZero() {
				return domain.Invalid("expected_updated_at is required")
			}
			return repo.Update(ctx, p.Item.ToDomain(), p.ExpectedUpdatedAt.UTC())
		}),
		wire.MethodItemsDelete: handleVoid(func(ctx context.Context, p wire.IDsParams) error {
			return repo.Delete(ctx, p.IDs)
		}),
	}
}
