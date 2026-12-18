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

func (r *itemClient) Get(ctx context.Context, id int64) (domain.Item, error) {
	res, err := read[wire.ItemResult](ctx, r.sup, wire.MethodItemsGet, wire.IDParams{ID: id})
	return res.Item.ToDomain(), err
}

func (r *itemClient) ByList(ctx context.Context, listID int64, filter domain.ItemFilter) ([]domain.Item, error) {
	params := wire.ByListParams{ListID: listID, Filter: wire.FilterFromDomain(filter)}
	res, err := read[wire.ItemsResult](ctx, r.sup, wire.MethodItemsByList, params)
	if err != nil {
		return nil, err
	}
	items := make([]domain.Item, len(res.Items))
	for i, it := range res.Items {
		items[i] = it.ToDomain()
	}
	return items, nil
}

func (r *itemClient) Update(ctx context.Context, item domain.Item, readAt time.Time) error {
	params := wire.ItemUpdateParams{Item: wire.ItemFromDomain(item), ExpectedUpdatedAt: readAt}
	_, err := write[wire.Empty](ctx, r.sup, wire.MethodItemsUpdate, params)
	return err
}

func (r *itemClient) Delete(ctx context.Context, id int64) error {
	_, err := write[wire.Empty](ctx, r.sup, wire.MethodItemsDelete, wire.IDParams{ID: id})
	return err
}
