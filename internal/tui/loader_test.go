package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

// countingItems counts the item reads and can fail them.
type countingItems struct {
	ItemService
	calls  atomic.Int64
	scopes []domain.ListScope
	mu     sync.Mutex
	fail   error
}

func (c *countingItems) ByLists(ctx context.Context, scope domain.ListScope, filter domain.ItemFilter) ([]domain.ListItems, error) {
	c.calls.Add(1)
	c.mu.Lock()
	c.scopes = append(c.scopes, scope)
	c.mu.Unlock()
	if c.fail != nil {
		return nil, c.fail
	}
	return c.ItemService.ByLists(ctx, scope, filter)
}

type rendezvousService struct {
	arrived sync.WaitGroup
}

func newRendezvous(n int) *rendezvousService {
	r := &rendezvousService{}
	r.arrived.Add(n)
	return r
}

func (r *rendezvousService) meet() error {
	done := make(chan struct{})
	go func() {
		r.arrived.Wait()
		close(done)
	}()
	r.arrived.Done()
	select {
	case <-done:
		return nil
	case <-time.After(2 * time.Second):
		return errors.New("the other call never started while this one was waiting")
	}
}

type meetingLists struct {
	ListService
	meeting *rendezvousService
}

func (m meetingLists) Summaries(ctx context.Context) ([]domain.ListSummary, error) {
	if err := m.meeting.meet(); err != nil {
		return nil, err
	}
	return m.ListService.Summaries(ctx)
}

type meetingStatuses struct {
	StatusService
	meeting *rendezvousService
}

func (m meetingStatuses) All(ctx context.Context) ([]domain.Status, error) {
	if err := m.meeting.meet(); err != nil {
		return nil, err
	}
	return m.StatusService.All(ctx)
}

func (m meetingStatuses) Refresh(ctx context.Context) ([]domain.Status, error) {
	if err := m.meeting.meet(); err != nil {
		return nil, err
	}
	return m.StatusService.Refresh(ctx)
}

func loaderOver(items ItemService) (*loader, *fakeBackend) {
	be := newFakeBackend()
	svc := be.services()
	return &loader{ctx: context.Background(), lists: svc.Lists, items: items, statuses: svc.Statuses, log: discardLog()}, be
}

func readsOf(ids ...int64) []listRead {
	reads := make([]listRead, len(ids))
	for i, id := range ids {
		reads[i] = listRead{listID: id, seq: i + 1}
	}
	return reads
}

func seededLoader(lists int) (*loader, *countingItems) {
	be := newFakeBackend()
	for i := range lists {
		be.seedList(fmt.Sprintf("List %d", i+1), fmt.Sprintf("item of %d", i+1))
	}
	svc := be.services()
	items := &countingItems{ItemService: svc.Items}
	return &loader{ctx: context.Background(), lists: svc.Lists, items: items, statuses: svc.Statuses, log: discardLog()}, items
}

func TestLoader_ReadsTheItemsOfSeveralListsInOneCall(t *testing.T) {
	l, items := seededLoader(12)
	msg := l.load(loadRequest{lists: readsOf(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12)})().(loadedMsg)
	if msg.err != nil {
		t.Fatal(msg.err)
	}
	if n := items.calls.Load(); n != 1 {
		t.Errorf("%d item reads for 12 lists, want 1", n)
	}
	for id := int64(1); id <= 12; id++ {
		got := msg.items[id]
		if len(got) != 1 || got[0].ListID != id {
			t.Errorf("list %d = %+v", id, got)
		}
	}
}

func TestLoader_AFailedReadFailsTheWholeLoad(t *testing.T) {
	l, items := seededLoader(3)
	items.fail = errors.New("store unavailable")
	msg := l.load(loadRequest{summaries: 1, lists: readsOf(1, 2)})().(loadedMsg)
	if msg.err == nil {
		t.Fatal("the load did not fail")
	}
}

func TestLoader_ReloadsSummariesAndStatusesTogetherWithTheItems(t *testing.T) {
	be := newFakeBackend()
	be.seedList("Work", "w1")
	svc := be.services()
	meeting := newRendezvous(3)
	l := &loader{ctx: context.Background(), lists: meetingLists{svc.Lists, meeting}, items: meetingItems{svc.Items, meeting}, statuses: meetingStatuses{svc.Statuses, meeting}, live: newLiveSync(nil, discardLog()), log: discardLog()}
	msg := l.load(loadRequest{summaries: 1, statuses: true, lists: readsOf(1)})().(loadedMsg)
	if msg.err != nil || len(msg.summaries) != 1 || len(msg.statuses) == 0 || len(msg.items) != 1 {
		t.Fatalf("msg = %+v", msg)
	}
}

func TestLoader_TheFirstLoadReadsTheSummariesTheStatusesAndEveryListTogether(t *testing.T) {
	be := newFakeBackend()
	be.seedList("Work", "w1")
	be.seedList("Home", "h1")
	svc := be.services()
	meeting := newRendezvous(3)
	items := meetingItems{svc.Items, meeting}
	l := &loader{ctx: context.Background(), lists: meetingLists{svc.Lists, meeting}, items: items, statuses: meetingStatuses{svc.Statuses, meeting}, live: newLiveSync(nil, discardLog()), log: discardLog()}
	msg := l.boot()().(bootMsg)
	if msg.err != nil || len(msg.summaries) != 2 || len(msg.statuses) == 0 || len(msg.items) != 2 {
		t.Fatalf("msg = %+v", msg)
	}
	if got := be.calls; !slices.Contains(got, "items all") {
		t.Errorf("calls = %v, want one read of every list", got)
	}
}

type meetingItems struct {
	ItemService
	meeting *rendezvousService
}

func (m meetingItems) ByLists(ctx context.Context, scope domain.ListScope, filter domain.ItemFilter) ([]domain.ListItems, error) {
	if err := m.meeting.meet(); err != nil {
		return nil, err
	}
	return m.ItemService.ByLists(ctx, scope, filter)
}
