package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/zion-off/blanc/internal/domain"
)

// Statuses reads and writes statuses through a catalog it keeps in memory.
// The catalog knows the built-in statuses without a read and reads the
// store once for the others. A caller that lives long keeps it current by
// handing every change of the store's change feed to Apply.
type Statuses struct {
	catalog *statusCatalog
	rec     Recorder
	log     *slog.Logger
}

func NewStatuses(repo StatusRepository, rec Recorder, log *slog.Logger) *Statuses {
	return &Statuses{catalog: newStatusCatalog(repo), rec: rec, log: componentLogger(log, "statuses", rec)}
}

// UnknownStatusError is the not_found of a status key that names no status.
type UnknownStatusError struct{ Key string }

func (e *UnknownStatusError) Error() string { return fmt.Sprintf("status %q not found", e.Key) }

func (e *UnknownStatusError) Unwrap() error { return domain.ErrNotFound }

func statusEvent(name string, status domain.Status) domain.Event {
	return domain.Event{Name: name, Status: &status}
}

// All returns every status in (position, key) order. It reads the store
// only when the catalog holds no statuses yet.
func (s *Statuses) All(ctx context.Context) ([]domain.Status, error) {
	statuses, err := s.catalog.all(ctx)
	if err != nil {
		return nil, failed(ctx, s.log, "list statuses", err)
	}
	return statuses, nil
}

// Refresh reads every status from the store again and returns them.
func (s *Statuses) Refresh(ctx context.Context) ([]domain.Status, error) {
	statuses, err := s.catalog.refresh(ctx)
	if err != nil {
		return nil, failed(ctx, s.log, "list statuses", err)
	}
	return statuses, nil
}

// Get returns the status with the key, or not_found.
func (s *Statuses) Get(ctx context.Context, key string) (domain.Status, error) {
	status, err := s.catalog.get(ctx, key)
	if err != nil {
		return domain.Status{}, failed(ctx, s.log, "get status", err, "key", key)
	}
	return status, nil
}

// Apply keeps the catalog in line with a change from the store's change
// feed: a created or deleted status is added or dropped, and a resync makes
// the next use read every status again. Other changes are ignored.
func (s *Statuses) Apply(change domain.Change) { s.catalog.apply(change) }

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
	stored, err := s.catalog.create(ctx, status)
	if err != nil {
		return domain.Status{}, failed(ctx, s.log, "add status", err, "key", status.Key)
	}
	s.log.InfoContext(ctx, "status added", "key", stored.Key, "name", stored.Name, "category", stored.Category)
	rec.publish(ctx, statusEvent(domain.EventStatusCreated, stored))
	return stored, nil
}

func (s *Statuses) keyFree(ctx context.Context, key string) error {
	_, err := s.catalog.get(ctx, key)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return nil
	case err != nil:
		return err
	}
	return domain.AlreadyExists("status", key)
}

func (s *Statuses) Remove(ctx context.Context, key string) error {
	status, err := s.catalog.get(ctx, key)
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
	if err := s.catalog.delete(ctx, key); err != nil {
		return failed(ctx, s.log, "remove status", err, "key", key)
	}
	s.log.InfoContext(ctx, "status removed", "key", key)
	rec.publish(ctx, deleted)
	return nil
}
