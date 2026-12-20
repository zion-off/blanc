package external

import (
	"context"
	"time"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store/external/wire"
)

type itemClient struct {
	sup *supervisor
}

func (r *itemClient) Create(ctx context.Context, item *domain.Item) error {
	res, err := write[wire.ItemResult](ctx, r.sup, wire.MethodItemsCreate, wire.ItemParams{Item: wire.ItemFromDomain(*item)})
	if err != nil {
		return err
	}
	*item = res.Item.ToDomain()
	return nil
}

func (r *itemClient) Get(ctx context.Context, ids []int64) ([]domain.Item, error) {
	res, err := read[wire.ItemsResult](ctx, r.sup, wire.MethodItemsGet, wire.IDsParams{IDs: ids})
	if err != nil {
		return nil, err
	}
	return wire.ItemsToDomain(res.Items), nil
}

func (r *itemClient) ByLists(ctx context.Context, scope domain.ListScope, filter domain.ItemFilter) ([]domain.ListItems, error) {
	params := wire.ByListsParams{Scope: wire.ListScopeFromDomain(scope), Filter: wire.FilterFromDomain(filter)}
	res, err := read[wire.ByListsResult](ctx, r.sup, wire.MethodItemsByLists, params)
	if err == nil {
		err = checkListEntries(scope, res.Lists)
	}
	if err != nil {
		return nil, err
	}
	return wire.ListItemsToDomain(res.Lists), nil
}

func (r *itemClient) Update(ctx context.Context, item domain.Item, readAt time.Time) error {
	params := wire.ItemUpdateParams{Item: wire.ItemFromDomain(item), ExpectedUpdatedAt: readAt}
	_, err := write[wire.Empty](ctx, r.sup, wire.MethodItemsUpdate, params)
	return err
}

func (r *itemClient) Delete(ctx context.Context, ids []int64) error {
	_, err := write[wire.Empty](ctx, r.sup, wire.MethodItemsDelete, wire.IDsParams{IDs: ids})
	return err
}
