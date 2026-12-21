package app_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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

func (s *countingStore) Items() app.ItemRepository { return countedItems{s.Store.Items(), s} }

func (s *countingStore) Statuses() app.StatusRepository {
	return countedStatuses{s.Store.Statuses(), s}
}

type countedItems struct {
	app.ItemRepository
	s *countingStore
}

func (r countedItems) Get(ctx context.Context, ids []int64) ([]domain.Item, error) {
	r.s.count("items.get")
	return r.ItemRepository.Get(ctx, ids)
}

func (r countedItems) Update(ctx context.Context, updates []domain.ItemUpdate) (domain.ItemsWritten, error) {
	r.s.count("items.update")
	return r.ItemRepository.Update(ctx, updates)
}

func (r countedItems) Create(ctx context.Context, listID int64, at domain.Placement, items []domain.ItemInput) (domain.ItemsWritten, error) {
	r.s.count("items.create")
	return r.ItemRepository.Create(ctx, listID, at, items)
}

func (r countedItems) Delete(ctx context.Context, ids []int64) error {
	r.s.count("items.delete")
	return r.ItemRepository.Delete(ctx, ids)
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

func (s *countingStore) Lists() app.ListRepository { return countedLists{s.Store.Lists(), s} }

func (s *countingStore) Retention() app.RetentionRepository {
	return countedRetention{s.Store.Retention(), s}
}

// countedLists counts every list request.
type countedLists struct {
	repo app.ListRepository
	s    *countingStore
}

func (r countedLists) Create(ctx context.Context, l *domain.List) error {
	r.s.count("lists.create")
	return r.repo.Create(ctx, l)
}

func (r countedLists) Get(ctx context.Context, id int64) (domain.List, error) {
	r.s.count("lists.get")
	return r.repo.Get(ctx, id)
}

func (r countedLists) FindByName(ctx context.Context, name string) (domain.List, error) {
	r.s.count("lists.find_by_name")
	return r.repo.FindByName(ctx, name)
}

func (r countedLists) All(ctx context.Context) ([]domain.List, error) {
	r.s.count("lists.all")
	return r.repo.All(ctx)
}

func (r countedLists) Summaries(ctx context.Context) ([]domain.ListSummary, error) {
	r.s.count("lists.summaries")
	return r.repo.Summaries(ctx)
}

func (r countedLists) Update(ctx context.Context, l domain.List, readAt time.Time) (domain.List, error) {
	r.s.count("lists.update")
	return r.repo.Update(ctx, l, readAt)
}

func (r countedLists) Delete(ctx context.Context, id int64) error {
	r.s.count("lists.delete")
	return r.repo.Delete(ctx, id)
}

// countedRetention counts every retention request.
type countedRetention struct {
	repo app.RetentionRepository
	s    *countingStore
}

func (r countedRetention) Get(ctx context.Context) (domain.RetentionSettings, error) {
	r.s.count("retention.get")
	return r.repo.Get(ctx)
}

func (r countedRetention) Set(ctx context.Context, p domain.RetentionPatch) (domain.RetentionSettings, error) {
	r.s.count("retention.set")
	return r.repo.Set(ctx, p)
}

func (r countedRetention) Sweep(ctx context.Context, s domain.Sweep) (domain.SweepResult, error) {
	r.s.count("lists.sweep")
	return r.repo.Sweep(ctx, s)
}

func requests(t *testing.T, st *countingStore, want map[string]int) {
	t.Helper()
	if got := st.take(); !maps.Equal(got, want) {
		t.Errorf("requests = %v, want %v", got, want)
	}
}

// refusing refuses every change to the item with the id.
type refusing struct{ id int64 }

func (r refusing) Check(_ context.Context, events []domain.Event) app.Verdict {
	if events[0].Item != nil && events[0].Item.ID == r.id {
		return app.Verdict{Refusals: []app.Refusal{{Source: "ci", Reason: "not this one"}}}
	}
	return app.Verdict{}
}

func batchFixture(t *testing.T, opts ...app.Option) (*app.Services, *countingStore, domain.List, []domain.Item) {
	t.Helper()
	st := countRequests(openSQLite(t))
	svc := servicesFor(st, opts...)
	list, err := svc.Lists.Create(context.Background(), "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	items := addItems(t, svc, list.ID, "one", "two", "three")
	st.take()
	return svc, st, list, items
}

func statusesOfItems(items []domain.Item) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.Status
	}
	return out
}

func TestItems_GetManyKeepsTheOrderAndNamesAMissingID(t *testing.T) {
	ctx := context.Background()
	svc, st, _, items := batchFixture(t)
	got, err := svc.Items.GetMany(ctx, []int64{items[2].ID, items[0].ID})
	if err != nil || len(got) != 2 || got[0].ID != items[2].ID || got[1].ID != items[0].ID {
		t.Fatalf("GetMany = %+v, %v; want items 3 and 1 in that order", got, err)
	}
	requests(t, st, map[string]int{"items.get": 1})

	_, err = svc.Items.GetMany(ctx, []int64{items[0].ID, 99})
	var entry *domain.BatchError
	if !errors.Is(err, domain.ErrNotFound) || !errors.As(err, &entry) || entry.Index != 1 || entry.ID != 99 {
		t.Errorf("error = %v, want not_found naming id 99 at index 1", err)
	}
}

func TestItems_AnUpdateOfHeldItemsIsOneWriteWithoutARead(t *testing.T) {
	ctx := context.Background()
	svc, st, _, items := batchFixture(t)
	done := domain.StatusDone
	written, err := svc.Items.Update(ctx, items, domain.ItemPatch{Status: &done})
	if err != nil {
		t.Fatal(err)
	}
	requests(t, st, map[string]int{"items.update": 1})
	if got := statusesOfItems(written.Items); !slices.Equal(got, []string{"done", "done", "done"}) {
		t.Errorf("statuses = %v, want every item done", got)
	}
}

func TestItems_AStaleHeldItemIsReadAgainAndWrittenOnce(t *testing.T) {
	ctx := context.Background()
	svc, st, _, items := batchFixture(t)
	title := "renamed"
	if _, err := svc.Items.Update(ctx, items[1:2], domain.ItemPatch{Title: &title}); err != nil {
		t.Fatal(err)
	}
	st.take()
	done := domain.StatusDone
	written, err := svc.Items.Update(ctx, items, domain.ItemPatch{Status: &done})
	if err != nil {
		t.Fatal(err)
	}
	requests(t, st, map[string]int{"items.update": 2, "items.get": 1})
	if written.Items[1].Title != title || written.Items[1].Status != done {
		t.Errorf("item 2 = %+v, want the concurrent title kept and the status set", written.Items[1])
	}
}

func TestItems_ABatchThatFailsInOneEntryAppliesNothing(t *testing.T) {
	ctx := context.Background()
	svc, _, list, items := batchFixture(t)
	if err := svc.Items.Delete(ctx, items[1:2]); err != nil {
		t.Fatal(err)
	}
	done := domain.StatusDone
	_, err := svc.Items.Update(ctx, items, domain.ItemPatch{Status: &done})
	var entry *domain.BatchError
	if !errors.Is(err, domain.ErrNotFound) || !errors.As(err, &entry) || entry.ID != items[1].ID {
		t.Fatalf("error = %v, want not_found naming item %d", err, items[1].ID)
	}
	left, _ := svc.Items.ByList(ctx, list.ID, domain.ItemFilter{})
	if got := statusesOfItems(left); !slices.Equal(got, []string{"todo", "todo"}) {
		t.Errorf("statuses = %v, want nothing applied", got)
	}
}

func TestItems_ARefusalOfOneChangeInABatchNamesItAndWritesNothing(t *testing.T) {
	ctx := context.Background()
	st := openSQLite(t)
	seed := servicesFor(st)
	list, _ := seed.Lists.Create(ctx, "Work", "")
	items := addItems(t, seed, list.ID, "one", "two", "three")
	sink := &captured{}
	svc := servicesFor(st, app.WithChangeChecker(refusing{id: items[2].ID}), app.WithEventSink(sink))

	done := domain.StatusDone
	_, err := svc.Items.Update(ctx, items, domain.ItemPatch{Status: &done})
	var entry *domain.BatchError
	var refused *app.RefusedError
	if !errors.As(err, &refused) || !errors.As(err, &entry) || entry.Index != 2 || entry.ID != items[2].ID {
		t.Fatalf("error = %v, want the refusal of entry 2, item %d", err, items[2].ID)
	}
	left, _ := svc.Items.ByList(ctx, list.ID, domain.ItemFilter{})
	if got := statusesOfItems(left); !slices.Equal(got, []string{"todo", "todo", "todo"}) {
		t.Errorf("statuses = %v, want nothing written", got)
	}
	if names := sink.names(); len(names) != 0 {
		t.Errorf("published %v for a refused batch", names)
	}
}

func TestItems_AddWritesEveryDraftInOneRequestNextToEachOther(t *testing.T) {
	ctx := context.Background()
	svc, st, list, items := batchFixture(t)
	drafts := []domain.ItemDraft{{Title: "a"}, {Title: "b"}, {Title: "c"}}
	written, err := svc.Items.Add(ctx, list.ID, domain.PlaceAfter(items[0].ID), drafts)
	if err != nil {
		t.Fatal(err)
	}
	requests(t, st, map[string]int{"items.create": 1})
	if len(written.Items) != 3 || written.Items[0].Title != "a" || written.Items[2].Title != "c" {
		t.Errorf("written = %+v, want a, b and c in order", written.Items)
	}
	if got, want := titles(t, svc, list.ID), []string{"one", "a", "b", "c", "two", "three"}; !equal(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestItems_AnUnknownStatusIsNotFoundAfterOneStatusRead(t *testing.T) {
	ctx := context.Background()
	svc, st, list, items := batchFixture(t)
	nope := "nope"
	_, err := svc.Items.Update(ctx, items[:1], domain.ItemPatch{Status: &nope})
	if !errors.Is(err, domain.ErrNotFound) || err.Error() != `status "nope" not found` {
		t.Errorf("error = %v, want status \"nope\" not found", err)
	}
	requests(t, st, map[string]int{"items.update": 1, "statuses.all": 1})

	_, err = svc.Items.Add(ctx, list.ID, domain.PlaceBottom(), []domain.ItemDraft{{Title: "x", Status: nope}})
	if !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("error = %v, want not_found", err)
	}
	requests(t, st, map[string]int{"items.create": 1})
}

func TestItems_ToggleOfABuiltinStatusReadsNoStatus(t *testing.T) {
	ctx := context.Background()
	svc, st, _, items := batchFixture(t)
	written, err := svc.Items.Toggle(ctx, items[0])
	if err != nil || written.Items[0].Status != domain.StatusDone {
		t.Fatalf("toggle = %+v, %v", written, err)
	}
	requests(t, st, map[string]int{"items.update": 1})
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

func TestStatuses_CachedAnswersFromTheCatalogWithoutARead(t *testing.T) {
	ctx := context.Background()
	st := countRequests(openSQLite(t))
	svc := servicesFor(st)
	if _, ok := svc.Statuses.Cached(); ok {
		t.Fatal("Cached before the first read reports statuses")
	}
	if _, err := svc.Statuses.All(ctx); err != nil {
		t.Fatal(err)
	}
	st.take()

	shipped := domain.Status{Key: "shipped", Name: "Shipped", Category: domain.CategoryClosed, Position: 9}
	svc.Statuses.Apply(domain.Change{Entity: domain.EntityStatus, Op: domain.OpCreated, Ref: "shipped", Status: &shipped})
	svc.Statuses.Apply(domain.Change{Entity: domain.EntityStatus, Op: domain.OpDeleted, Ref: domain.StatusBlocked})
	cached, ok := svc.Statuses.Cached()
	keys := make([]string, len(cached))
	for i, s := range cached {
		keys[i] = s.Key
	}
	if want := []string{"todo", "in-progress", "done", "cancelled", "shipped"}; !ok || !slices.Equal(keys, want) {
		t.Errorf("Cached = %v, %v; want %v, true", keys, ok, want)
	}
	requests(t, st, map[string]int{})

	svc.Statuses.Apply(domain.Change{Op: domain.OpResync})
	if _, ok := svc.Statuses.Cached(); ok {
		t.Error("Cached after a resync reports statuses before they are read again")
	}
	requests(t, st, map[string]int{})
}

// slowRefusing refuses the change to the item with the id at once and
// answers every other change only when its check is stopped or after a
// while, counting the changes it was asked about.
type slowRefusing struct {
	id    int64
	asked atomic.Int32
}

func (r *slowRefusing) Check(ctx context.Context, events []domain.Event) app.Verdict {
	r.asked.Add(1)
	if events[0].Item.ID == r.id {
		return app.Verdict{Refusals: []app.Refusal{{Source: "ci", Reason: "not this one"}}}
	}
	select {
	case <-ctx.Done():
	case <-time.After(2 * time.Second):
	}
	return app.Verdict{}
}

func TestItems_TheFirstRefusalStopsTheOtherChecksOfABatch(t *testing.T) {
	ctx := context.Background()
	st := openSQLite(t)
	seed := servicesFor(st)
	list, _ := seed.Lists.Create(ctx, "Work", "")
	names := make([]string, 20)
	for i := range names {
		names[i] = fmt.Sprintf("item %d", i)
	}
	items := addItems(t, seed, list.ID, names...)
	checker := &slowRefusing{id: items[0].ID}
	svc := servicesFor(st, app.WithChangeChecker(checker))

	started := time.Now()
	done := domain.StatusDone
	_, err := svc.Items.Update(ctx, items, domain.ItemPatch{Status: &done})
	var entry *domain.BatchError
	var refused *app.RefusedError
	if !errors.As(err, &refused) || !errors.As(err, &entry) || entry.Index != 0 {
		t.Fatalf("error = %v, want the refusal of entry 0", err)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Errorf("the refused batch took %v, want an answer without waiting for the other checks", elapsed)
	}
	if asked := int(checker.asked.Load()); asked >= len(items) {
		t.Errorf("the checker was asked about %d changes, want fewer than the %d of the batch", asked, len(items))
	}
}
