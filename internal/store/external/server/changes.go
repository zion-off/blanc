package server

import (
	"context"
	"log/slog"
	"sync"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store/external/wire"
)

type notifier interface {
	notify(method string, params any) error
}

type subscriptions struct {
	feed     app.ChangeFeed
	out      notifier
	lifetime context.Context
	log      *slog.Logger

	mu   sync.Mutex
	subs map[string]app.Subscription
	wg   sync.WaitGroup
}

func newSubscriptions(lifetime context.Context, feed app.ChangeFeed, out notifier, log *slog.Logger) *subscriptions {
	return &subscriptions{feed: feed, out: out, lifetime: lifetime, log: log, subs: map[string]app.Subscription{}}
}

func (s *subscriptions) handlers() table {
	return table{
		wire.MethodChangesSubscribe: handle(func(ctx context.Context, p wire.SubscribeParams) (wire.SubscribeResult, error) {
			return wire.SubscribeResult{SubscriptionID: p.SubscriptionID}, s.subscribe(p.SubscriptionID)
		}),
		wire.MethodChangesWatch: handleVoid(func(ctx context.Context, p wire.WatchParams) error {
			return s.watch(p.SubscriptionID, p.Scope.ToDomain())
		}),
		wire.MethodChangesUnsubscribe: handleVoid(func(ctx context.Context, p wire.UnsubscribeParams) error {
			return s.unsubscribe(p.SubscriptionID)
		}),
	}
}

func (s *subscriptions) subscribe(id string) error {
	if id == "" {
		return domain.Invalid("subscription_id must not be empty")
	}
	if err := s.claim(id); err != nil {
		return err
	}
	sub, err := s.feed.Subscribe(s.lifetime)
	if err != nil {
		s.release(id)
		s.log.Error("opening subscription failed", "subscription_id", id, "error", err)
		return err
	}
	s.mu.Lock()
	s.subs[id] = sub
	s.mu.Unlock()
	s.wg.Add(1)
	go s.forward(id, sub)
	s.log.Info("subscription opened", "subscription_id", id)
	return nil
}

func (s *subscriptions) claim(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, taken := s.subs[id]; taken {
		s.log.Warn("rejecting duplicate subscription id", "subscription_id", id)
		return domain.AlreadyExists("subscription", id)
	}
	s.subs[id] = nil
	return nil
}

func (s *subscriptions) release(id string) {
	s.mu.Lock()
	delete(s.subs, id)
	s.mu.Unlock()
}

func (s *subscriptions) forward(id string, sub app.Subscription) {
	defer s.wg.Done()
	for change := range sub.Changes() {
		params := wire.EventParams{SubscriptionID: id, Change: wire.ChangeFromDomain(change)}
		if err := s.out.notify(wire.MethodChangesEvent, params); err != nil {
			s.log.Warn("could not deliver change event", "subscription_id", id, "error", err)
			return
		}
	}
}

func (s *subscriptions) watch(id string, scope domain.ChangeScope) error {
	sub, err := s.find(id)
	if err != nil {
		return err
	}
	sub.Watch(scope)
	return nil
}

func (s *subscriptions) unsubscribe(id string) error {
	s.mu.Lock()
	sub := s.subs[id]
	if sub != nil {
		delete(s.subs, id)
	}
	s.mu.Unlock()
	if sub == nil {
		return domain.NotFound("subscription", id)
	}
	s.log.Info("subscription closed", "subscription_id", id)
	return sub.Close()
}

func (s *subscriptions) find(id string) (app.Subscription, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sub := s.subs[id]
	if sub == nil {
		return nil, domain.NotFound("subscription", id)
	}
	return sub, nil
}

func (s *subscriptions) closeAll() {
	s.mu.Lock()
	open := s.subs
	s.subs = map[string]app.Subscription{}
	s.mu.Unlock()
	for id, sub := range open {
		if sub == nil {
			continue
		}
		if err := sub.Close(); err != nil {
			s.log.Warn("closing subscription failed", "subscription_id", id, "error", err)
		}
	}
	s.wg.Wait()
}
