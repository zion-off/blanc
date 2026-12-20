package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store/external/wire"
)

type scopeLog struct {
	mu     sync.Mutex
	scopes []int64
}

func (l *scopeLog) add(scope domain.ChangeScope) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(scope.ListIDs) == 1 {
		l.scopes = append(l.scopes, scope.ListIDs[0])
	}
}

func (l *scopeLog) snapshot() []int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]int64(nil), l.scopes...)
}

type recordingSub struct {
	app.Subscription
	log *scopeLog
}

func (r *recordingSub) Watch(scope domain.ChangeScope) {
	r.log.add(scope)
	r.Subscription.Watch(scope)
}

type recordingFeed struct {
	app.ChangeFeed
	log *scopeLog
}

func (r *recordingFeed) Subscribe(ctx context.Context) (app.Subscription, error) {
	sub, err := r.ChangeFeed.Subscribe(ctx)
	if err != nil {
		return nil, err
	}
	return &recordingSub{Subscription: sub, log: r.log}, nil
}

type recordingStore struct {
	app.Store
	feed *recordingFeed
}

func (r *recordingStore) Changes() app.ChangeFeed { return r.feed }

func TestPipelinedWatchesApplyInArrivalOrder(t *testing.T) {
	const watches = 200
	log := &scopeLog{}
	h := startWrapped(t, func(st app.Store) app.Store {
		return &recordingStore{Store: st, feed: &recordingFeed{ChangeFeed: st.Changes(), log: log}}
	})
	h.initialize()
	if res := h.call(wire.MethodChangesSubscribe, wire.SubscribeParams{SubscriptionID: "s1"}); res.Error != nil {
		t.Fatalf("subscribe: %v", res.Error)
	}

	var batch strings.Builder
	for i := 1; i <= watches; i++ {
		msg, err := wire.NewNotification(wire.MethodChangesWatch, wire.WatchParams{SubscriptionID: "s1", Scope: wire.Scope{ListIDs: []int64{int64(i)}}})
		if err != nil {
			t.Fatal(err)
		}
		line, _ := wire.Encode(msg)
		batch.Write(line)
	}
	h.sendRaw(strings.TrimSuffix(batch.String(), "\n"))

	deadline := time.Now().Add(5 * time.Second)
	for len(log.snapshot()) < watches && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	got := log.snapshot()
	if len(got) != watches {
		t.Fatalf("applied %d watches, want %d", len(got), watches)
	}
	for i, scope := range got {
		if scope != int64(i+1) {
			t.Fatalf("watch %d applied as scope %d", i+1, scope)
		}
	}
}

func TestPipelinedDuplicateSubscribeIsRejected(t *testing.T) {
	const ids, copies = 10, 4
	h := start(t)
	h.initialize()

	var batch strings.Builder
	for c := 0; c < copies; c++ {
		for i := 0; i < ids; i++ {
			h.nextID++
			req, err := wire.NewRequest(int64(h.nextID), wire.MethodChangesSubscribe, wire.SubscribeParams{SubscriptionID: fmt.Sprintf("sub-%d", i)})
			if err != nil {
				t.Fatal(err)
			}
			line, _ := wire.Encode(req)
			batch.Write(line)
		}
	}
	h.sendRaw(strings.TrimSuffix(batch.String(), "\n"))

	accepted := map[string]int{}
	rejected := 0
	for range ids * copies {
		msg := h.read()
		switch {
		case msg.Error == nil:
			var res wire.SubscribeResult
			if err := json.Unmarshal(msg.Result, &res); err != nil {
				t.Fatal(err)
			}
			accepted[res.SubscriptionID]++
		case msg.Error.Data != nil && msg.Error.Data.Kind == wire.KindAlreadyExists:
			rejected++
		default:
			t.Fatalf("unexpected error %+v", msg.Error)
		}
	}
	total := 0
	for id, n := range accepted {
		total += n
		if n != 1 {
			t.Errorf("subscription %s accepted %d times", id, n)
		}
	}
	if total != ids || rejected != ids*(copies-1) {
		t.Errorf("%d accepts for %d ids and %d rejections, want %d and %d", total, ids, rejected, ids, ids*(copies-1))
	}

	h.in.Close()
	select {
	case <-h.done:
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not return after EOF")
	}
}

func TestVoidMethodsReplyNull(t *testing.T) {
	h := start(t)
	h.initialize()
	call := func(method string, params any, out any) {
		t.Helper()
		res := h.call(method, params)
		if res.Error != nil {
			t.Fatalf("%s: %v", method, res.Error)
		}
		if out != nil {
			if err := json.Unmarshal(res.Result, out); err != nil {
				t.Fatalf("%s: %v", method, err)
			}
		}
	}
	void := func(method string, params any) {
		t.Helper()
		res := h.call(method, params)
		if res.Error != nil {
			t.Errorf("%s: %v", method, res.Error)
			return
		}
		if string(res.Result) != "null" {
			t.Errorf("%s result = %s, want null", method, res.Result)
		}
	}

	list, _ := domain.NewList("Work", "", domain.UserAuthor, time.Now())
	var created wire.ListResult
	call(wire.MethodListsCreate, wire.ListParams{List: wire.ListFromDomain(list)}, &created)
	item, _ := domain.NewItem(created.List.ID, domain.ItemDraft{Title: "task", Status: domain.StatusTodo}, domain.UserAuthor, time.Now())
	var made wire.ItemsWrittenResult
	call(wire.MethodItemsCreate, wire.ItemsCreateParams{ListID: created.List.ID, Items: wire.ItemInputsFromDomain([]domain.ItemInput{item.Input()})}, &made)
	status, _ := domain.NewStatus("someday", "Someday", domain.CategoryOpen)
	call(wire.MethodStatusesCreate, wire.StatusParams{Status: wire.StatusFromDomain(status)}, nil)
	call(wire.MethodChangesSubscribe, wire.SubscribeParams{SubscriptionID: "s1"}, nil)

	created.List.Name = "Renamed"
	var renamed wire.ListResult
	call(wire.MethodListsUpdate, wire.ListUpdateParams{List: created.List, ExpectedUpdatedAt: created.List.UpdatedAt}, &renamed)
	if renamed.List.Name != "Renamed" || renamed.List.ID != created.List.ID {
		t.Errorf("lists.update result = %+v, want the list as stored", renamed.List)
	}
	stored := made.Items[0]
	update := wire.ItemUpdate{ID: stored.ID, ExpectedUpdatedAt: stored.UpdatedAt, Title: "renamed", Status: stored.Status, Authorship: stored.Authorship, UpdatedAt: stored.UpdatedAt.Add(time.Second)}
	var updated wire.ItemsWrittenResult
	call(wire.MethodItemsUpdate, wire.ItemsUpdateParams{Updates: []wire.ItemUpdate{update}}, &updated)
	if len(updated.Items) != 1 || updated.Items[0].Title != "renamed" || updated.Respaced == nil {
		t.Errorf("items.update result = %+v, want the item as stored and an empty respaced", updated)
	}
	void(wire.MethodChangesWatch, wire.WatchParams{SubscriptionID: "s1", Scope: wire.Scope{AllLists: true}})
	void(wire.MethodItemsDelete, wire.IDsParams{IDs: []int64{stored.ID}})
	void(wire.MethodStatusesDelete, wire.KeyParams{Key: "someday"})
	void(wire.MethodListsDelete, wire.IDParams{ID: created.List.ID})
	void(wire.MethodChangesUnsubscribe, wire.UnsubscribeParams{SubscriptionID: "s1"})
}

func TestShutdownBeforeInitializeIsNotInitialized(t *testing.T) {
	h := start(t)
	wantError(t, h.call(wire.MethodShutdown, nil), wire.CodeNotInitialized, "")
	h.sendRaw(`{"jsonrpc":"2.0","method":"shutdown"}`)
	wantError(t, h.call(wire.MethodListsAll, nil), wire.CodeNotInitialized, "")
	select {
	case <-h.done:
		t.Fatal("Serve returned after a shutdown before initialize")
	default:
	}
	h.in.Close()
	select {
	case err := <-h.done:
		if err != nil {
			t.Errorf("Serve returned %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not return after EOF")
	}
}

// slowFeed takes a while to open a subscription, as a feed on another
// machine does.
type slowFeed struct{ *recordingFeed }

func (f slowFeed) Subscribe(ctx context.Context) (app.Subscription, error) {
	time.Sleep(50 * time.Millisecond)
	return f.recordingFeed.Subscribe(ctx)
}

type slowFeedStore struct {
	app.Store
	feed slowFeed
}

func (s *slowFeedStore) Changes() app.ChangeFeed { return s.feed }

func TestAWatchSentBeforeTheSubscribeIsAnsweredAppliesToIt(t *testing.T) {
	log := &scopeLog{}
	h := startWrapped(t, func(st app.Store) app.Store {
		return &slowFeedStore{Store: st, feed: slowFeed{&recordingFeed{ChangeFeed: st.Changes(), log: log}}}
	})
	h.initialize()
	h.nextID++
	subscribe, err := wire.NewRequest(int64(h.nextID), wire.MethodChangesSubscribe, wire.SubscribeParams{SubscriptionID: "s1"})
	if err != nil {
		t.Fatal(err)
	}
	watch, err := wire.NewNotification(wire.MethodChangesWatch, wire.WatchParams{SubscriptionID: "s1", Scope: wire.Scope{ListIDs: []int64{7}}})
	if err != nil {
		t.Fatal(err)
	}
	first, _ := wire.Encode(subscribe)
	second, _ := wire.Encode(watch)
	h.sendRaw(strings.TrimSuffix(string(first)+string(second), "\n"))
	if res := h.read(); res.Error != nil {
		t.Fatalf("subscribe: %v", res.Error)
	}
	deadline := time.Now().Add(2 * time.Second)
	for len(log.snapshot()) == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := log.snapshot(); len(got) != 1 || got[0] != 7 {
		t.Fatalf("applied scopes %v, want the watch sent right after the subscribe", got)
	}
}
