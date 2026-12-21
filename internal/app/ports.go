package app

import (
	"context"
	"io"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

type ListRepository interface {
	Create(ctx context.Context, list *domain.List) error
	Get(ctx context.Context, id int64) (domain.List, error)
	FindByName(ctx context.Context, name string) (domain.List, error)
	All(ctx context.Context) ([]domain.List, error)
	Summaries(ctx context.Context) ([]domain.ListSummary, error)
	// Update replaces the list if it still has the updated_at readAt and
	// returns it as stored.
	Update(ctx context.Context, list domain.List, readAt time.Time) (domain.List, error)
	Delete(ctx context.Context, id int64) error
}

type ItemRepository interface {
	// Get returns the items with the given ids that exist, in the order
	// each id first appears.
	Get(ctx context.Context, ids []int64) ([]domain.Item, error)
	// ByLists returns one entry per list of the scope, with the list's
	// items that match filter in (rank, id) order.
	ByLists(ctx context.Context, scope domain.ListScope, filter domain.ItemFilter) ([]domain.ListItems, error)
	// Create adds items to a list, in order and next to each other, at a
	// placement. The store ignores their ID, ListID and Rank.
	Create(ctx context.Context, listID int64, at domain.Placement, items []domain.Item) (domain.ItemsWritten, error)
	Update(ctx context.Context, item domain.Item, readAt time.Time) error
	Delete(ctx context.Context, ids []int64) error
}

type StatusRepository interface {
	// Create adds a custom status and returns it as stored.
	Create(ctx context.Context, status domain.Status) (domain.Status, error)
	Get(ctx context.Context, key string) (domain.Status, error)
	All(ctx context.Context) ([]domain.Status, error)
	Delete(ctx context.Context, key string) error
}

type Subscription interface {
	Changes() <-chan domain.Change
	Watch(scope domain.ChangeScope)
	Close() error
}

type ChangeFeed interface {
	Subscribe(ctx context.Context) (Subscription, error)
}

type Store interface {
	Lists() ListRepository
	Items() ItemRepository
	Statuses() StatusRepository
	Changes() ChangeFeed
	io.Closer
}

type Clock interface {
	Now() time.Time
}

type SystemClock struct{}

func (SystemClock) Now() time.Time { return time.Now().UTC() }
