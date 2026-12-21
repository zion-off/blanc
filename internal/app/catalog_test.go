package app_test

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

// heldStatuses is a status store whose second read waits until the test
// lets it answer.
type heldStatuses struct {
	app.StatusRepository
	statuses []domain.Status
	reads    int
	reading  chan struct{}
	release  chan struct{}
}

func newHeldStatuses() *heldStatuses {
	return &heldStatuses{statuses: domain.BuiltinStatuses(), reading: make(chan struct{}), release: make(chan struct{})}
}

func (h *heldStatuses) All(context.Context) ([]domain.Status, error) {
	h.reads++
	statuses := slices.Clone(h.statuses)
	if h.reads == 2 {
		h.reading <- struct{}{}
		<-h.release
	}
	return statuses, nil
}

func newCatalogStatuses(t *testing.T, repo app.StatusRepository) *app.Statuses {
	t.Helper()
	s := app.NewStatuses(repo, app.NewRecorder(app.SystemClock{}, domain.UserAuthor, nil), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if _, err := s.All(context.Background()); err != nil {
		t.Fatal(err)
	}
	return s
}

// refreshing starts a refresh and returns once it waits for the store, with
// a channel that closes when the refresh has returned.
func refreshing(t *testing.T, s *app.Statuses, repo *heldStatuses) <-chan struct{} {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, err := s.Refresh(context.Background()); err != nil {
			t.Error(err)
		}
	}()
	<-repo.reading
	return done
}

func TestStatuses_CachedDoesNotWaitForARefresh(t *testing.T) {
	repo := newHeldStatuses()
	s := newCatalogStatuses(t, repo)
	done := refreshing(t, s, repo)
	defer func() { close(repo.release); <-done }()
	answered := make(chan bool, 1)
	go func() {
		_, ok := s.Cached()
		answered <- ok
	}()
	select {
	case ok := <-answered:
		if !ok {
			t.Fatal("the catalog let go of its statuses while it read them again")
		}
	case <-time.After(time.Second):
		t.Fatal("Cached waited for the store read of a refresh")
	}
}

func hasStatus(statuses []domain.Status, key string) bool {
	return slices.ContainsFunc(statuses, func(st domain.Status) bool { return st.Key == key })
}

func TestStatuses_AChangeWhileARefreshReadsIsNotOverwritten(t *testing.T) {
	removed := domain.Status{Key: "blocked", Name: "Blocked", Category: domain.CategoryActive, Position: 98}
	added := domain.Status{Key: "review", Name: "Review", Category: domain.CategoryActive, Position: 99}
	repo := newHeldStatuses()
	repo.statuses = append(repo.statuses, removed)
	s := newCatalogStatuses(t, repo)
	done := refreshing(t, s, repo)
	// While the refresh waits with the statuses as they were, one status
	// is added and another removed, in the store and in the catalog.
	repo.statuses = append(slices.DeleteFunc(slices.Clone(repo.statuses), func(st domain.Status) bool { return st.Key == removed.Key }), added)
	s.Apply(domain.Change{Entity: domain.EntityStatus, Op: domain.OpCreated, Ref: added.Key, Status: &added})
	s.Apply(domain.Change{Entity: domain.EntityStatus, Op: domain.OpDeleted, Ref: removed.Key})
	close(repo.release)
	<-done
	if cached, ok := s.Cached(); ok && (!hasStatus(cached, added.Key) || hasStatus(cached, removed.Key)) {
		t.Fatalf("the refresh overwrote the changes the catalog learned while it read: %v", cached)
	}
	statuses, err := s.All(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !hasStatus(statuses, added.Key) || hasStatus(statuses, removed.Key) {
		t.Fatalf("after the refresh, All = %v, want %s present and %s gone", statuses, added.Key, removed.Key)
	}
}
