package app

import (
	"cmp"
	"context"
	"slices"
	"sync"

	"github.com/zion-off/blanc/internal/domain"
)

// statusCatalog keeps the statuses of a store in memory. It knows the
// built-in statuses without asking the store, reads every status the first
// time it needs another one, and then answers from memory until a change
// tells it otherwise. Status writes go through it, so it learns of its own.
// It reads the store outside mu, so answers from memory never wait for a
// read.
type statusCatalog struct {
	repo    StatusRepository
	builtin map[string]domain.Status

	// reading lets one store read run at a time.
	reading sync.Mutex

	mu       sync.Mutex
	loaded   bool
	statuses []domain.Status
	// learned counts the changes the catalog took in other than by reading.
	learned int
}

func newStatusCatalog(repo StatusRepository) *statusCatalog {
	builtin := map[string]domain.Status{}
	for _, s := range domain.BuiltinStatuses() {
		builtin[s.Key] = s
	}
	return &statusCatalog{repo: repo, builtin: builtin}
}

// all returns every status in (position, key) order, reading the store if
// the catalog holds none.
func (c *statusCatalog) all(ctx context.Context) ([]domain.Status, error) {
	c.reading.Lock()
	defer c.reading.Unlock()
	if statuses, ok := c.cached(); ok {
		return statuses, nil
	}
	return c.read(ctx)
}

// cached returns every status in (position, key) order without reading
// the store, and false when the catalog holds none.
func (c *statusCatalog) cached() ([]domain.Status, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.loaded {
		return nil, false
	}
	return slices.Clone(c.statuses), true
}

// refresh reads every status from the store again.
func (c *statusCatalog) refresh(ctx context.Context) ([]domain.Status, error) {
	c.reading.Lock()
	defer c.reading.Unlock()
	return c.read(ctx)
}

// get returns the status with the key, or an *UnknownStatusError. A
// built-in status needs no read.
func (c *statusCatalog) get(ctx context.Context, key string) (domain.Status, error) {
	statuses, ok := c.cached()
	if !ok {
		if s, ok := c.builtin[key]; ok {
			return s, nil
		}
		var err error
		if statuses, err = c.all(ctx); err != nil {
			return domain.Status{}, err
		}
	}
	if i := statusIndex(statuses, key); i >= 0 {
		return statuses[i], nil
	}
	return domain.Status{}, &UnknownStatusError{Key: key}
}

// read reads every status from the store and keeps them. A change taken in
// while the read was on its way may be missing from its answer, so then
// the catalog forgets its statuses instead and the next use reads them
// again. The caller holds reading.
func (c *statusCatalog) read(ctx context.Context) ([]domain.Status, error) {
	c.mu.Lock()
	learned := c.learned
	c.mu.Unlock()
	statuses, err := c.repo.All(ctx)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.learned == learned {
		c.statuses, c.loaded = statuses, true
	} else {
		c.statuses, c.loaded = nil, false
	}
	return slices.Clone(statuses), nil
}

func statusIndex(statuses []domain.Status, key string) int {
	return slices.IndexFunc(statuses, func(s domain.Status) bool { return s.Key == key })
}

// create adds a status to the store and records it as stored.
func (c *statusCatalog) create(ctx context.Context, status domain.Status) (domain.Status, error) {
	stored, err := c.repo.Create(ctx, status)
	if err != nil {
		return domain.Status{}, err
	}
	c.put(stored)
	return stored, nil
}

// delete deletes the status with the key from the store and forgets it.
func (c *statusCatalog) delete(ctx context.Context, key string) error {
	if err := c.repo.Delete(ctx, key); err != nil {
		return err
	}
	c.remove(key)
	return nil
}

// put records a status as the store holds it.
func (c *statusCatalog) put(status domain.Status) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.learned++
	if !c.loaded {
		return
	}
	if i := statusIndex(c.statuses, status.Key); i >= 0 {
		c.statuses[i] = status
		return
	}
	c.statuses = append(c.statuses, status)
	slices.SortFunc(c.statuses, func(a, b domain.Status) int {
		return cmp.Or(cmp.Compare(a.Position, b.Position), cmp.Compare(a.Key, b.Key))
	})
}

// remove forgets the status with the key.
func (c *statusCatalog) remove(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.learned++
	if i := statusIndex(c.statuses, key); i >= 0 {
		c.statuses = slices.Delete(c.statuses, i, i+1)
	}
}

// forget drops every status read, so the next use reads them again.
func (c *statusCatalog) forget() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.learned++
	c.loaded, c.statuses = false, nil
}

// apply brings the catalog in line with a change the store reported.
func (c *statusCatalog) apply(change domain.Change) {
	switch {
	case change.Op == domain.OpResync:
		c.forget()
	case change.Entity != domain.EntityStatus:
	case change.Op == domain.OpDeleted:
		c.remove(change.Ref)
	case change.Status != nil:
		c.put(*change.Status)
	default:
		c.forget()
	}
}
