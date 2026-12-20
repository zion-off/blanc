package external

import (
	"context"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store/external/wire"
)

type itemClient struct {
	sup *supervisor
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

func (r *itemClient) Create(ctx context.Context, listID int64, at domain.Placement, items []domain.ItemInput) (domain.ItemsWritten, error) {
	placement := wire.PlacementFromDomain(at)
	params := wire.ItemsCreateParams{ListID: listID, Placement: &placement, Items: wire.ItemInputsFromDomain(items)}
	res, err := write[wire.ItemsWrittenResult](ctx, r.sup, wire.MethodItemsCreate, params)
	if err == nil {
		err = checkWritten(wire.MethodItemsCreate, res, len(items))
	}
	if err != nil {
		return domain.ItemsWritten{}, err
	}
	return res.ToDomain(), nil
}

func (r *itemClient) Update(ctx context.Context, updates []domain.ItemUpdate) (domain.ItemsWritten, error) {
	params := wire.ItemsUpdateParams{Updates: wire.ItemUpdatesFromDomain(updates)}
	res, err := write[wire.ItemsWrittenResult](ctx, r.sup, wire.MethodItemsUpdate, params)
	if err == nil {
		err = checkWritten(wire.MethodItemsUpdate, res, len(updates))
	}
	if err != nil {
		return domain.ItemsWritten{}, err
	}
	return res.ToDomain(), nil
}

func (r *itemClient) Delete(ctx context.Context, ids []int64) error {
	_, err := write[wire.Empty](ctx, r.sup, wire.MethodItemsDelete, wire.IDsParams{IDs: ids})
	return err
}
