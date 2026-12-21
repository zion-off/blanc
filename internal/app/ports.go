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

// ItemRepository reads items by id and by list, and writes them in batches
// that apply all or nothing. A failed entry of a batch is reported as a
// *domain.BatchError. The store picks every rank.
type ItemRepository interface {
	// Get returns the items with the given ids that exist, in the order
	// each id first appears.
	Get(ctx context.Context, ids []int64) ([]domain.Item, error)
	// ByLists returns one entry per list of the scope, with the list's
	// items that match filter in (rank, id) order.
	ByLists(ctx context.Context, scope domain.ListScope, filter domain.ItemFilter) ([]domain.ListItems, error)
	// Create adds items to the list listID, in order and next to each
	// other, at a placement.
	Create(ctx context.Context, listID int64, at domain.Placement, items []domain.ItemInput) (domain.ItemsWritten, error)
	Update(ctx context.Context, updates []domain.ItemUpdate) (domain.ItemsWritten, error)
	Delete(ctx context.Context, ids []int64) error
}

type StatusRepository interface {
	// Create adds a custom status and returns it as stored.
	Create(ctx context.Context, status domain.Status) (domain.Status, error)
	Get(ctx context.Context, key string) (domain.Status, error)
	All(ctx context.Context) ([]domain.Status, error)
	Delete(ctx context.Context, key string) error
}

// RetentionSettingsRepository keeps the retention periods shared by every
// client of the store. The store keeps the numbers and nothing else.
type RetentionSettingsRepository interface {
	// Get returns the stored settings; a period never set is nil.
	Get(ctx context.Context) (domain.RetentionSettings, error)
	// Set applies patch and returns the settings as stored.
	Set(ctx context.Context, patch domain.RetentionPatch) (domain.RetentionSettings, error)
}

// ListSweeper runs retention sweeps. The caller works out the cut-offs;
// the store applies them in one atomic step and reports each list it
// archives or deletes as a change.
type ListSweeper interface {
	Sweep(ctx context.Context, sweep domain.Sweep) (domain.SweepResult, error)
}

// RetentionRepository is a store's retention settings and sweeps.
type RetentionRepository interface {
	RetentionSettingsRepository
	ListSweeper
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
	Retention() RetentionRepository
	Changes() ChangeFeed
	io.Closer
}

type Clock interface {
	Now() time.Time
}

type SystemClock struct{}

func (SystemClock) Now() time.Time { return time.Now().UTC() }
