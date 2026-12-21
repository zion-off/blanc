package tui

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

type gatedItems struct {
	ItemService
	inflight, peak atomic.Int64
	failList       int64
	hold           time.Duration
}

func (g *gatedItems) ByList(ctx context.Context, listID int64, filter domain.ItemFilter) ([]domain.Item, error) {
	now := g.inflight.Add(1)
	defer g.inflight.Add(-1)
	for {
		peak := g.peak.Load()
		if now <= peak || g.peak.CompareAndSwap(peak, now) {
			break
		}
	}
	select {
	case <-time.After(g.hold):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if listID == g.failList {
		return nil, errors.New("store unavailable")
	}
	return []domain.Item{{ID: listID * 10, ListID: listID, Title: fmt.Sprintf("item of %d", listID)}}, nil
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

func loaderOver(items ItemService) (*loader, *fakeBackend) {
	be := newFakeBackend()
	svc := be.services()
	return &loader{ctx: context.Background(), lists: svc.Lists, items: items, statuses: svc.Statuses, log: discardLog()}, be
}

func queriesFor(n int) []itemQuery {
	queries := make([]itemQuery, n)
	for i := range queries {
		queries[i] = itemQuery{listID: int64(i + 1), text: fmt.Sprintf("q%d", i)}
	}
	return queries
}

func TestLoader_FetchesTheItemsOfSeveralListsConcurrentlyWithinTheLimit(t *testing.T) {
	items := &gatedItems{hold: 30 * time.Millisecond}
	l, _ := loaderOver(items)
	started := time.Now()
	msg := l.load(reloadPlan{}, queriesFor(12))().(loadedMsg)
	if msg.err != nil {
		t.Fatal(msg.err)
	}
	if peak := items.peak.Load(); peak < 2 || peak > maxConcurrentLoads {
		t.Errorf("peak concurrency = %d, want between 2 and %d", peak, maxConcurrentLoads)
	}
	if took := time.Since(started); took > 12*30*time.Millisecond/2 {
		t.Errorf("loading 12 lists took %v; the fetches look serial", took)
	}
}

func TestLoader_KeepsEachListsItemsAndTheTextItWasAskedWith(t *testing.T) {
	l, _ := loaderOver(&gatedItems{hold: time.Millisecond})
	msg := l.load(reloadPlan{}, queriesFor(12))().(loadedMsg)
	if len(msg.items) != 12 {
		t.Fatalf("items for %d lists, want 12", len(msg.items))
	}
	for i := range 12 {
		id := int64(i + 1)
		got := msg.items[id]
		if len(got.items) != 1 || got.items[0].ListID != id || got.text != fmt.Sprintf("q%d", i) {
			t.Errorf("list %d = %+v", id, got)
		}
	}
}

func TestLoader_OneFailingListFailsTheWholeLoad(t *testing.T) {
	l, _ := loaderOver(&gatedItems{hold: time.Millisecond, failList: 5})
	msg := l.load(reloadPlan{}, queriesFor(8))().(loadedMsg)
	if msg.err == nil || msg.items != nil {
		t.Fatalf("err = %v, items = %v; want the error and no items", msg.err, msg.items)
	}
}

func TestLoader_ReloadsSummariesAndStatusesTogetherWithTheItems(t *testing.T) {
	be := newFakeBackend()
	be.seedList("Work", "w1")
	svc := be.services()
	meeting := newRendezvous(2)
	l := &loader{ctx: context.Background(), lists: meetingLists{svc.Lists, meeting}, items: svc.Items, statuses: meetingStatuses{svc.Statuses, meeting}, log: discardLog()}
	msg := l.load(reloadPlan{summaries: true, statuses: true}, queriesFor(1))().(loadedMsg)
	if msg.err != nil || len(msg.summaries) != 1 || len(msg.statuses) == 0 || len(msg.items) != 1 {
		t.Fatalf("msg = %+v", msg)
	}
}

func TestLoader_TheFirstLoadFetchesTheSummariesAndTheStatusesTogether(t *testing.T) {
	be := newFakeBackend()
	be.seedList("Work", "w1")
	svc := be.services()
	meeting := newRendezvous(2)
	l := &loader{ctx: context.Background(), lists: meetingLists{svc.Lists, meeting}, items: svc.Items, statuses: meetingStatuses{svc.Statuses, meeting}, live: newLiveSync(nil, discardLog()), log: discardLog()}
	msg := l.boot(ViewSpec{All: true})().(bootMsg)
	if msg.err != nil || len(msg.summaries) != 1 || len(msg.statuses) == 0 || len(msg.ids) != 1 {
		t.Fatalf("msg = %+v", msg)
	}
}
