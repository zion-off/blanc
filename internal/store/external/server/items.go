package server

import (
	"context"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store/external/wire"
)

func itemHandlers(repo app.ItemRepository) table {
	return table{
		wire.MethodItemsGet: handle(func(ctx context.Context, p wire.IDsParams) (wire.ItemsResult, error) {
			items, err := repo.Get(ctx, p.IDs)
			return wire.ItemsResult{Items: wire.ItemsFromDomain(items)}, err
		}),
		wire.MethodItemsByLists: handle(func(ctx context.Context, p wire.ByListsParams) (wire.ByListsResult, error) {
			lists, err := repo.ByLists(ctx, p.Scope.ToDomain(), p.Filter.ToDomain())
			return wire.ByListsResult{Lists: wire.ListItemsFromDomain(lists)}, err
		}),
		wire.MethodItemsCreate: handle(func(ctx context.Context, p wire.ItemsCreateParams) (wire.ItemsWrittenResult, error) {
			at, err := placement(p.Placement)
			if err != nil {
				return wire.ItemsWrittenResult{}, err
			}
			written, err := repo.Create(ctx, p.ListID, at, wire.ItemInputsToDomain(p.ListID, p.Items))
			return wire.ItemsWrittenFromDomain(written), err
		}),
		wire.MethodItemsUpdate: handle(func(ctx context.Context, p wire.ItemsUpdateParams) (wire.ItemsWrittenResult, error) {
			updates, err := wire.ItemUpdatesToDomain(p.Updates)
			if err != nil {
				return wire.ItemsWrittenResult{}, err
			}
			for i, u := range updates {
				if u.ReadAt.IsZero() {
					return wire.ItemsWrittenResult{}, domain.InEntry(i, u.Item.ID, domain.Invalid("expected_updated_at is required"))
				}
			}
			written, err := repo.Update(ctx, updates)
			return wire.ItemsWrittenFromDomain(written), err
		}),
		wire.MethodItemsDelete: handleVoid(func(ctx context.Context, p wire.IDsParams) error {
			return repo.Delete(ctx, p.IDs)
		}),
	}
}

// placement converts the placement of items.create, bottom when it is
// left out.
func placement(p *wire.Placement) (domain.Placement, error) {
	if p == nil {
		return domain.PlaceBottom(), nil
	}
	return p.ToDomain()
}
