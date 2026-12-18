package app

import (
	"context"
	"log/slog"

	"github.com/zion-off/blanc/internal/domain"
)

type Statuses struct {
	repo  StatusRepository
	clock Clock
	sink  EventSink
	log   *slog.Logger
}

func NewStatuses(repo StatusRepository, clock Clock, sink EventSink, log *slog.Logger) *Statuses {
	return &Statuses{repo: repo, clock: clock, sink: sink, log: log.With("component", "statuses")}
}

func (s *Statuses) publish(ctx context.Context, name string, status domain.Status) {
	s.sink.Publish(ctx, domain.Event{Name: name, At: s.clock.Now(), Status: &status})
}

func (s *Statuses) All(ctx context.Context) ([]domain.Status, error) {
	statuses, err := s.repo.All(ctx)
	if err != nil {
		return nil, failed(ctx, s.log, "list statuses", err)
	}
	return statuses, nil
}

func (s *Statuses) Get(ctx context.Context, key string) (domain.Status, error) {
	status, err := s.repo.Get(ctx, key)
	if err != nil {
		return domain.Status{}, failed(ctx, s.log, "get status", err, "key", key)
	}
	return status, nil
}

func (s *Statuses) Add(ctx context.Context, key, name string, category domain.Category) (domain.Status, error) {
	status, err := domain.NewStatus(key, name, category)
	if err != nil {
		return domain.Status{}, failed(ctx, s.log, "add status", err, "key", key)
	}
	if err := s.repo.Create(ctx, status); err != nil {
		return domain.Status{}, failed(ctx, s.log, "add status", err, "key", status.Key)
	}
	s.log.InfoContext(ctx, "status added", "key", status.Key, "name", status.Name, "category", status.Category)
	stored, err := s.repo.Get(ctx, status.Key)
	if err != nil {
		return domain.Status{}, failed(ctx, s.log, "add status", err, "key", status.Key)
	}
	s.publish(ctx, domain.EventStatusCreated, stored)
	return stored, nil
}

func (s *Statuses) Remove(ctx context.Context, key string) error {
	status, err := s.repo.Get(ctx, key)
	if err != nil {
		return failed(ctx, s.log, "remove status", err, "key", key)
	}
	if status.Builtin {
		return failed(ctx, s.log, "remove status", domain.Invalid("built-in status %q cannot be removed", key), "key", key)
	}
	if err := s.repo.Delete(ctx, key); err != nil {
		return failed(ctx, s.log, "remove status", err, "key", key)
	}
	s.log.InfoContext(ctx, "status removed", "key", key)
	s.publish(ctx, domain.EventStatusDeleted, status)
	return nil
}
