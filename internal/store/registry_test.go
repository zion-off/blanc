package store_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store"
)

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

func factoryReturning(st app.Store, err error, seen *store.Options) store.Factory {
	return func(_ context.Context, spec store.Spec, _ *slog.Logger) (app.Store, error) {
		if seen != nil {
			*seen = spec.Options
		}
		return st, err
	}
}

func TestRegistry_OpensRegisteredBackendWithOptions(t *testing.T) {
	var seen store.Options
	r := store.NewRegistry()
	r.Register("mem", factoryReturning(nil, nil, &seen))

	if _, err := r.Open(context.Background(), "mem", store.Spec{Options: store.Options{"path": "/x"}}, discard); err != nil {
		t.Fatal(err)
	}
	if seen["path"] != "/x" {
		t.Errorf("options not passed through: %v", seen)
	}
}

func TestRegistry_PassesTheBuiltinStatusesToTheFactory(t *testing.T) {
	var seen store.Spec
	r := store.NewRegistry()
	r.Register("mem", func(_ context.Context, spec store.Spec, _ *slog.Logger) (app.Store, error) {
		seen = spec
		return nil, nil
	})
	builtins := []domain.Status{{Key: "triage", Name: "Triage", Category: domain.CategoryOpen, Builtin: true}}
	if _, err := r.Open(context.Background(), "mem", store.Spec{Builtins: builtins}, discard); err != nil {
		t.Fatal(err)
	}
	if len(seen.Builtins) != 1 || seen.Builtins[0] != builtins[0] {
		t.Errorf("builtins not passed through: %+v", seen.Builtins)
	}
}

func TestRegistry_UnknownBackend(t *testing.T) {
	r := store.NewRegistry()
	r.Register("b", factoryReturning(nil, nil, nil))
	r.Register("a", factoryReturning(nil, nil, nil))

	_, err := r.Open(context.Background(), "nope", store.Spec{}, discard)
	if !errors.Is(err, domain.ErrInvalid) || !strings.Contains(err.Error(), "[a b]") {
		t.Errorf("got %v, want ErrInvalid listing the built-in backends sorted", err)
	}
}

func TestRegistry_FallbackResolvesUnknownNames(t *testing.T) {
	var asked string
	r := store.NewRegistry()
	r.Fallback(func(backend string, _ store.Options) (store.Factory, error) {
		asked = backend
		return factoryReturning(nil, nil, nil), nil
	})
	if _, err := r.Open(context.Background(), "remote", store.Spec{}, discard); err != nil || asked != "remote" {
		t.Errorf("fallback not used: asked=%q err=%v", asked, err)
	}

	r.Fallback(func(string, store.Options) (store.Factory, error) { return nil, errors.New("not on PATH") })
	if _, err := r.Open(context.Background(), "remote", store.Spec{}, discard); err == nil || !strings.Contains(err.Error(), "not on PATH") {
		t.Errorf("resolver error swallowed: %v", err)
	}
}

func TestRegistry_RegisteredBackendWinsOverFallback(t *testing.T) {
	r := store.NewRegistry()
	r.Register("sqlite", factoryReturning(nil, nil, nil))
	r.Fallback(func(string, store.Options) (store.Factory, error) { return nil, errors.New("must not be called") })
	if _, err := r.Open(context.Background(), "sqlite", store.Spec{}, discard); err != nil {
		t.Errorf("fallback shadowed a built-in backend: %v", err)
	}
}

func TestRegistry_FactoryErrorIsWrappedWithBackendName(t *testing.T) {
	boom := errors.New("disk on fire")
	r := store.NewRegistry()
	r.Register("mem", factoryReturning(nil, boom, nil))
	_, err := r.Open(context.Background(), "mem", store.Spec{}, discard)
	if !errors.Is(err, boom) || !strings.Contains(err.Error(), "open mem backend") {
		t.Errorf("got %v", err)
	}
}

func TestOptions_Get(t *testing.T) {
	o := store.Options{"a": "1", "empty": ""}
	if o.Get("a", "x") != "1" || o.Get("empty", "x") != "x" || o.Get("missing", "x") != "x" {
		t.Error("Get must fall back for missing and empty values")
	}
}

func TestRegistry_UnresolvedBackendIsLogged(t *testing.T) {
	var logged strings.Builder
	log := slog.New(slog.NewTextHandler(&logged, nil))
	r := store.NewRegistry()
	r.Fallback(func(string, store.Options) (store.Factory, error) { return nil, domain.Invalid("not on PATH") })

	if _, err := r.Open(context.Background(), "remote", store.Spec{}, log); err == nil {
		t.Fatal("open succeeded without a factory")
	}
	if out := logged.String(); !strings.Contains(out, "level=ERROR") || !strings.Contains(out, "backend=remote") || !strings.Contains(out, `error="not on PATH"`) {
		t.Errorf("log = %q, want an error naming the backend and the cause", out)
	}
}

func TestIsBareName(t *testing.T) {
	for _, name := range []string{"sqlite", "pg", "my-store", "v1.2", "...", ".hidden"} {
		if !store.IsBareName(name) {
			t.Errorf("IsBareName(%q) = false, want true", name)
		}
	}
	for _, name := range []string{"", ".", "..", "x/payload", `x\payload`, "/abs", "../up", "./here"} {
		if store.IsBareName(name) {
			t.Errorf("IsBareName(%q) = true, want false", name)
		}
	}
}
