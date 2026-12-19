package app

import (
	"context"
	"errors"
	"log/slog"

	"github.com/zion-off/blanc/internal/domain"
)

type Statuses struct {
	repo StatusRepository
	rec  Recorder
	log  *slog.Logger
}

func NewStatuses(repo StatusRepository, rec Recorder, log *slog.Logger) *Statuses {
	return &Statuses{repo: repo, rec: rec, log: componentLogger(log, "statuses", rec)}
}

func statusEvent(name string, status domain.Status) domain.Event {
	return domain.Event{Name: name, Status: &status}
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
	if err := s.keyFree(ctx, status.Key); err != nil {
		return domain.Status{}, failed(ctx, s.log, "add status", err, "key", status.Key)
	}
	rec := s.rec.begin()
	if err := rec.check(ctx, statusEvent(domain.EventStatusCreated, status)); err != nil {
		return domain.Status{}, failed(ctx, s.log, "add status", err, "key", status.Key)
	}
	if err := s.repo.Create(ctx, status); err != nil {
		return domain.Status{}, failed(ctx, s.log, "add status", err, "key", status.Key)
	}
	s.log.InfoContext(ctx, "status added", "key", status.Key, "name", status.Name, "category", status.Category)
	stored, err := s.repo.Get(ctx, status.Key)
	if err != nil {
		return domain.Status{}, failed(ctx, s.log, "add status", err, "key", status.Key)
	}
	rec.publish(ctx, statusEvent(domain.EventStatusCreated, stored))
	return stored, nil
}

func (s *Statuses) keyFree(ctx context.Context, key string) error {
	_, err := s.repo.Get(ctx, key)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return nil
	case err != nil:
		return err
	}
	return domain.AlreadyExists("status", key)
}

func (s *Statuses) Remove(ctx context.Context, key string) error {
	status, err := s.repo.Get(ctx, key)
	if err != nil {
		return failed(ctx, s.log, "remove status", err, "key", key)
	}
	if status.Builtin {
		return failed(ctx, s.log, "remove status", domain.Invalid("built-in status %q cannot be removed", key), "key", key)
	}
	rec := s.rec.begin()
	deleted := statusEvent(domain.EventStatusDeleted, status)
	if err := rec.check(ctx, deleted); err != nil {
		return failed(ctx, s.log, "remove status", err, "key", key)
	}
	if err := s.repo.Delete(ctx, key); err != nil {
		return failed(ctx, s.log, "remove status", err, "key", key)
	}
	s.log.InfoContext(ctx, "status removed", "key", key)
	rec.publish(ctx, deleted)
	return nil
}
