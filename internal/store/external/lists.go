package external

import (
	"context"
	"time"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store/external/wire"
)

type listClient struct {
	sup *supervisor
}

func (r *listClient) Create(ctx context.Context, list *domain.List) error {
	res, err := write[wire.ListResult](ctx, r.sup, wire.MethodListsCreate, wire.ListParams{List: wire.ListFromDomain(*list)})
	if err != nil {
		return err
	}
	*list = res.List.ToDomain()
	return nil
}

func (r *listClient) Get(ctx context.Context, id int64) (domain.List, error) {
	res, err := read[wire.ListResult](ctx, r.sup, wire.MethodListsGet, wire.IDParams{ID: id})
	return res.List.ToDomain(), err
}

func (r *listClient) FindByName(ctx context.Context, name string) (domain.List, error) {
	res, err := read[wire.ListResult](ctx, r.sup, wire.MethodListsFindByName, wire.NameParams{Name: name})
	return res.List.ToDomain(), err
}

func (r *listClient) All(ctx context.Context) ([]domain.List, error) {
	res, err := read[wire.ListsResult](ctx, r.sup, wire.MethodListsAll, nil)
	if err != nil {
		return nil, err
	}
	lists := make([]domain.List, len(res.Lists))
	for i, l := range res.Lists {
		lists[i] = l.ToDomain()
	}
	return lists, nil
}

func (r *listClient) Summaries(ctx context.Context) ([]domain.ListSummary, error) {
	res, err := read[wire.SummariesResult](ctx, r.sup, wire.MethodListsSummaries, nil)
	if err != nil {
		return nil, err
	}
	summaries := make([]domain.ListSummary, len(res.Lists))
	for i, s := range res.Lists {
		summaries[i] = s.ToDomain()
	}
	return summaries, nil
}

func (r *listClient) Update(ctx context.Context, list domain.List, readAt time.Time) (domain.List, error) {
	params := wire.ListUpdateParams{List: wire.ListFromDomain(list), ExpectedUpdatedAt: readAt}
	res, err := write[wire.ListResult](ctx, r.sup, wire.MethodListsUpdate, params)
	return res.List.ToDomain(), err
}

func (r *listClient) Delete(ctx context.Context, id int64) error {
	_, err := write[wire.Empty](ctx, r.sup, wire.MethodListsDelete, wire.IDParams{ID: id})
	return err
}
