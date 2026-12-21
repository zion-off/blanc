package store

import (
	"context"
	"fmt"
	"log/slog"
	"sort"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

type Options map[string]string

// OptionPath is the option of a backend that keeps its data in a file: the
// file's path. blanc expands a leading ~/ in it and makes a relative one
// relative to the directory blanc runs in.
const OptionPath = "path"

func (o Options) Get(key, fallback string) string {
	if v, ok := o[key]; ok && v != "" {
		return v
	}
	return fallback
}

// Spec is what a store is opened with: its options, and the built-in
// statuses it must have. The host owns the list of built-in statuses; a
// store has none of its own.
type Spec struct {
	Options  Options
	Builtins []domain.Status
}

type Factory func(ctx context.Context, spec Spec, log *slog.Logger) (app.Store, error)

type Resolver func(backend string, opts Options) (Factory, error)

type Registry struct {
	factories map[string]Factory
	resolver  Resolver
}

func NewRegistry() *Registry {
	return &Registry{factories: map[string]Factory{}}
}

func (r *Registry) Register(name string, factory Factory) {
	r.factories[name] = factory
}

func (r *Registry) Fallback(resolver Resolver) {
	r.resolver = resolver
}

func (r *Registry) Names() []string {
	names := make([]string, 0, len(r.factories))
	for name := range r.factories {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (r *Registry) Open(ctx context.Context, backend string, spec Spec, log *slog.Logger) (app.Store, error) {
	factory, err := r.factoryFor(backend, spec.Options)
	if err != nil {
		log.ErrorContext(ctx, "store backend not resolved", "backend", backend, "error", err)
		return nil, err
	}
	st, err := factory(ctx, spec, log.With("backend", backend))
	if err != nil {
		return nil, fmt.Errorf("open %s backend: %w", backend, err)
	}
	log.InfoContext(ctx, "store opened", "backend", backend)
	return st, nil
}

func (r *Registry) factoryFor(backend string, opts Options) (Factory, error) {
	if factory, ok := r.factories[backend]; ok {
		return factory, nil
	}
	if r.resolver == nil {
		return nil, domain.Invalid("unknown backend %q; built in: %v", backend, r.Names())
	}
	return r.resolver(backend, opts)
}
