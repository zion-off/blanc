package app_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
	"testing"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

// countingStore counts the requests each repository method receives.
type countingStore struct {
	app.Store
	mu    sync.Mutex
	calls map[string]int
}

func countRequests(st app.Store) *countingStore {
	return &countingStore{Store: st, calls: map[string]int{}}
}

func (s *countingStore) count(method string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls[method]++
}

func (s *countingStore) take() map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	calls := s.calls
	s.calls = map[string]int{}
	return calls
}

func (s *countingStore) Statuses() app.StatusRepository {
	return countedStatuses{s.Store.Statuses(), s}
}

type countedStatuses struct {
	app.StatusRepository
	s *countingStore
}

func (r countedStatuses) All(ctx context.Context) ([]domain.Status, error) {
	r.s.count("statuses.all")
	return r.StatusRepository.All(ctx)
}

func (r countedStatuses) Get(ctx context.Context, key string) (domain.Status, error) {
	r.s.count("statuses.get")
	return r.StatusRepository.Get(ctx, key)
}

func requests(t *testing.T, st *countingStore, want map[string]int) {
	t.Helper()
	if got := st.take(); !maps.Equal(got, want) {
		t.Errorf("requests = %v, want %v", got, want)
	}
}

func TestStatuses_TheCatalogReadsOnceAndFollowsChanges(t *testing.T) {
	ctx := context.Background()
	st := countRequests(openSQLite(t))
	svc := servicesFor(st)
	other := servicesFor(st.Store)
	if _, err := other.Statuses.Add(ctx, "review", "Review", domain.CategoryActive); err != nil {
		t.Fatal(err)
	}

	if s, err := svc.Statuses.Get(ctx, domain.StatusDone); err != nil || !s.Closed() {
		t.Fatalf("built-in done = %+v, %v", s, err)
	}
	requests(t, st, map[string]int{})
	for range 2 {
		if _, err := svc.Statuses.Get(ctx, "review"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.Statuses.All(ctx); err != nil {
		t.Fatal(err)
	}
	requests(t, st, map[string]int{"statuses.all": 1})

	shipped := domain.Status{Key: "shipped", Name: "Shipped", Category: domain.CategoryClosed, Position: 9}
	svc.Statuses.Apply(domain.Change{Entity: domain.EntityStatus, Op: domain.OpCreated, Ref: "shipped", Status: &shipped})
	svc.Statuses.Apply(domain.Change{Entity: domain.EntityStatus, Op: domain.OpDeleted, Ref: "review"})
	all, err := svc.Statuses.All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	keys := make([]string, len(all))
	for i, s := range all {
		keys[i] = s.Key
	}
	if want := []string{"todo", "in-progress", "blocked", "done", "cancelled", "shipped"}; !slices.Equal(keys, want) {
		t.Errorf("statuses = %v, want %v", keys, want)
	}
	if _, err := svc.Statuses.Get(ctx, "review"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("deleted status: %v, want not_found", err)
	}
	requests(t, st, map[string]int{})

	svc.Statuses.Apply(domain.Change{Op: domain.OpResync})
	if _, err := svc.Statuses.Get(ctx, "review"); err != nil {
		t.Errorf("after a resync: %v, want the status read again", err)
	}
	requests(t, st, map[string]int{"statuses.all": 1})
}
