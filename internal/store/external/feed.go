package external

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store/external/wire"
)

const unsubscribeTimeout = time.Second

type feedClient struct {
	log       *slog.Logger
	sup       *supervisor
	supported atomic.Bool
	nextSub   atomic.Int64

	mu   sync.Mutex
	subs map[string]*subscription
}

func newFeedClient(log *slog.Logger) *feedClient {
	return &feedClient{log: log.With("component", "external-feed"), subs: map[string]*subscription{}}
}

func (f *feedClient) attach(s *supervisor) { f.sup = s }

func (f *feedClient) setSupported(v bool) { f.supported.Store(v) }

func (f *feedClient) route(msg wire.Message) {
	if msg.Method != wire.MethodChangesEvent {
		f.log.Debug("ignoring unknown notification from backend", "method", msg.Method)
		return
	}
	var params wire.EventParams
	if err := json.Unmarshal(msg.Params, &params); err != nil {
		f.log.Warn("ignoring malformed change event", "error", err)
		return
	}
	f.mu.Lock()
	sub := f.subs[params.SubscriptionID]
	f.mu.Unlock()
	if sub == nil {
		f.log.Debug("dropping change event for unknown subscription", "subscription_id", params.SubscriptionID)
		return
	}
	if sub.queue.push(params.Change.ToDomain()) {
		f.log.Warn("changes arrived faster than they were read; dropped the backlog for a resync", "subscription_id", sub.id, "limit", maxQueuedChanges)
	}
}

// Subscribe returns once the subscribe request is written, without waiting
// for its answer, so requests sent after it follow on the connection at
// once. A refused subscription ends: its changes channel closes.
func (f *feedClient) Subscribe(ctx context.Context) (app.Subscription, error) {
	if !f.supported.Load() {
		return nil, errors.New("backend does not support change notifications")
	}
	id := fmt.Sprintf("sub-%d", f.nextSub.Add(1))
	sub := newSubscription(id, f)
	f.register(sub)
	answer, err := f.sup.send(ctx, wire.MethodChangesSubscribe, wire.SubscribeParams{SubscriptionID: id})
	if err != nil {
		f.unregister(id)
		sub.queue.close()
		return nil, fmt.Errorf("subscribe to backend changes: %w", err)
	}
	sub.active.Store(true)
	go sub.pump()
	go sub.confirm(answer)
	go func() {
		select {
		case <-ctx.Done():
			sub.Close()
		case <-sub.queue.done:
		}
	}()
	f.log.Debug("subscribe sent", "subscription_id", id)
	return sub, nil
}

func (f *feedClient) register(sub *subscription) {
	f.mu.Lock()
	f.subs[sub.id] = sub
	f.mu.Unlock()
}

func (f *feedClient) unregister(id string) {
	f.mu.Lock()
	delete(f.subs, id)
	f.mu.Unlock()
}

func (f *feedClient) activeSubscriptions() []*subscription {
	f.mu.Lock()
	defer f.mu.Unlock()
	subs := make([]*subscription, 0, len(f.subs))
	for _, s := range f.subs {
		if s.active.Load() {
			subs = append(subs, s)
		}
	}
	return subs
}

func (f *feedClient) resubscribe(ctx context.Context, c *conn) error {
	for _, sub := range f.activeSubscriptions() {
		err := c.call(ctx, wire.MethodChangesSubscribe, wire.SubscribeParams{SubscriptionID: sub.id}, nil)
		if errors.Is(err, ErrBackendExited) || ctx.Err() != nil {
			return err
		}
		if err != nil {
			f.log.Warn("could not re-establish subscription; closing it", "subscription_id", sub.id, "error", err)
			f.unregister(sub.id)
			sub.queue.close()
			continue
		}
		f.log.Info("subscription re-established", "subscription_id", sub.id)
	}
	return nil
}

func (f *feedClient) reapply(c *conn) {
	for _, sub := range f.activeSubscriptions() {
		sub.sendScope(c)
		sub.queue.push(domain.Change{Op: domain.OpResync})
	}
}

func (f *feedClient) closeAll() {
	f.mu.Lock()
	subs := make([]*subscription, 0, len(f.subs))
	for _, s := range f.subs {
		subs = append(subs, s)
	}
	f.subs = map[string]*subscription{}
	f.mu.Unlock()
	for _, s := range subs {
		s.queue.close()
	}
}

type subscription struct {
	id        string
	feed      *feedClient
	queue     *changeQueue
	out       chan domain.Change
	active    atomic.Bool
	closeOnce sync.Once

	scopeMu sync.Mutex
	scope   domain.ChangeScope
}

func newSubscription(id string, feed *feedClient) *subscription {
	return &subscription{id: id, feed: feed, queue: newChangeQueue(maxQueuedChanges), out: make(chan domain.Change)}
}

func (s *subscription) Changes() <-chan domain.Change { return s.out }

// confirm waits for the answer to the subscribe request. A refusal, or no
// answer within the request timeout, ends the subscription. A backend that
// exits first leaves the subscription to the restart, which subscribes it
// again, or closes it when the backend cannot come back.
func (s *subscription) confirm(answer *pendingCall) {
	ctx, cancel, _ := s.feed.sup.withTimeout(context.Background())
	defer cancel()
	err := answer.wait(ctx, nil)
	switch {
	case err == nil:
		s.feed.log.Debug("subscribed", "subscription_id", s.id)
	case errors.Is(err, ErrBackendExited), errors.Is(err, ErrClosed):
	default:
		s.feed.log.Warn("backend refused the subscription; live updates end", "subscription_id", s.id, "error", err)
		s.feed.unregister(s.id)
		s.queue.close()
	}
}

func (s *subscription) Watch(scope domain.ChangeScope) {
	s.scopeMu.Lock()
	defer s.scopeMu.Unlock()
	s.scope = domain.ChangeScope{AllLists: scope.AllLists, ListIDs: append([]int64(nil), scope.ListIDs...)}
	if err := s.feed.sup.notify(wire.MethodChangesWatch, s.watchParams()); err != nil {
		s.feed.log.Debug("scope kept for the next connection", "subscription_id", s.id, "error", err)
		return
	}
	s.feed.log.Debug("scope changed", "subscription_id", s.id, "all_lists", scope.AllLists, "list_ids", scope.ListIDs)
}

func (s *subscription) watchParams() wire.WatchParams {
	return wire.WatchParams{SubscriptionID: s.id, Scope: wire.ScopeFromDomain(s.scope)}
}

func (s *subscription) sendScope(c *conn) {
	s.scopeMu.Lock()
	defer s.scopeMu.Unlock()
	if err := c.notify(wire.MethodChangesWatch, s.watchParams()); err != nil {
		s.feed.log.Warn("could not restore watch scope", "subscription_id", s.id, "error", err)
	}
}

func (s *subscription) Close() error {
	s.closeOnce.Do(func() {
		s.feed.unregister(s.id)
		ctx, cancel := context.WithTimeout(context.Background(), unsubscribeTimeout)
		defer cancel()
		params := wire.UnsubscribeParams{SubscriptionID: s.id}
		if _, err := write[wire.Empty](ctx, s.feed.sup, wire.MethodChangesUnsubscribe, params); err != nil {
			s.feed.log.Debug("unsubscribe not acknowledged", "subscription_id", s.id, "error", err)
		}
		s.queue.close()
	})
	return nil
}

func (s *subscription) pump() {
	defer close(s.out)
	for {
		change, ok := s.queue.pop()
		if !ok {
			return
		}
		select {
		case s.out <- change:
		case <-s.queue.done:
			return
		}
	}
}
