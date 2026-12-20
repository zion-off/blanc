package server

import (
	"context"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/store/external/wire"

	"github.com/zion-off/blanc/internal/domain"
)

func listHandlers(repo app.ListRepository) table {
	return table{
		wire.MethodListsCreate: handle(func(ctx context.Context, p wire.ListParams) (wire.ListResult, error) {
			list := p.List.ToDomain()
			if err := repo.Create(ctx, &list); err != nil {
				return wire.ListResult{}, err
			}
			return wire.ListResult{List: wire.ListFromDomain(list)}, nil
		}),
		wire.MethodListsGet: handle(func(ctx context.Context, p wire.IDParams) (wire.ListResult, error) {
			list, err := repo.Get(ctx, p.ID)
			return wire.ListResult{List: wire.ListFromDomain(list)}, err
		}),
		wire.MethodListsFindByName: handle(func(ctx context.Context, p wire.NameParams) (wire.ListResult, error) {
			list, err := repo.FindByName(ctx, p.Name)
			return wire.ListResult{List: wire.ListFromDomain(list)}, err
		}),
		wire.MethodListsAll: handle(func(ctx context.Context, _ wire.Empty) (wire.ListsResult, error) {
			lists, err := repo.All(ctx)
			if err != nil {
				return wire.ListsResult{}, err
			}
			out := wire.ListsResult{Lists: make([]wire.List, len(lists))}
			for i, l := range lists {
				out.Lists[i] = wire.ListFromDomain(l)
			}
			return out, nil
		}),
		wire.MethodListsSummaries: handle(func(ctx context.Context, _ wire.Empty) (wire.SummariesResult, error) {
			summaries, err := repo.Summaries(ctx)
			if err != nil {
				return wire.SummariesResult{}, err
			}
			out := wire.SummariesResult{Lists: make([]wire.ListSummary, len(summaries))}
			for i, s := range summaries {
				out.Lists[i] = wire.SummaryFromDomain(s)
			}
			return out, nil
		}),
		wire.MethodListsUpdate: handle(func(ctx context.Context, p wire.ListUpdateParams) (wire.ListResult, error) {
			if p.ExpectedUpdatedAt.IsZero() {
				return wire.ListResult{}, domain.Invalid("expected_updated_at is required")
			}
			list, err := repo.Update(ctx, p.List.ToDomain(), p.ExpectedUpdatedAt.UTC())
			return wire.ListResult{List: wire.ListFromDomain(list)}, err
		}),
		wire.MethodListsDelete: handleVoid(func(ctx context.Context, p wire.IDParams) error {
			return repo.Delete(ctx, p.ID)
		}),
	}
}
