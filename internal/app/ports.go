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
	Update(ctx context.Context, list domain.List, readAt time.Time) error
	Delete(ctx context.Context, id int64) error
}

type ItemRepository interface {
	Create(ctx context.Context, item *domain.Item) error
	Get(ctx context.Context, id int64) (domain.Item, error)
	ByList(ctx context.Context, listID int64, filter domain.ItemFilter) ([]domain.Item, error)
	Update(ctx context.Context, item domain.Item, readAt time.Time) error
	Delete(ctx context.Context, id int64) error
}

type StatusRepository interface {
	Create(ctx context.Context, status domain.Status) error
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
