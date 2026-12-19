package plugins

import (
	"log/slog"
	"os/exec"
	"slices"
	"sync"

	"github.com/zion-off/blanc/internal/hooks"
)

const (
	EnvBin    = "BLANC_BIN"
	envAuthor = "BLANC_AUTHOR"
)

type Settings struct {
	Env      []string
	StateDir string
}

type Set struct {
	plugins []*plugin
	log     *slog.Logger
	calls   runningCalls
}

type runningCalls struct {
	mu     sync.Mutex
	closed bool
	wg     sync.WaitGroup
}

func (r *runningCalls) begin() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return false
	}
	r.wg.Add(1)
	return true
}

func (r *runningCalls) end() { r.wg.Done() }

func (r *runningCalls) close() {
	r.mu.Lock()
	r.closed = true
	r.mu.Unlock()
	r.wg.Wait()
}

func NewSet(specs []Spec, settings Settings, log *slog.Logger) *Set {
	return newSet(specs, settings, log, processExecutor{}, exec.LookPath)
}

func newSet(specs []Spec, settings Settings, log *slog.Logger, exec executor, lookPath func(string) (string, error)) *Set {
	log = log.With("component", "plugins")
	cache := newCache(settings.StateDir, log)
	set := &Set{plugins: make([]*plugin, 0, len(specs)), log: log}
	for position, spec := range specs {
		p := &plugin{spec: spec, position: position, exec: exec, cache: cache, log: log, env: callEnv(spec.Name, settings.Env), calls: &set.calls}
		p.path, p.missing = lookPath(spec.Program())
		if p.missing != nil {
			log.Warn("plugin not found", "plugin", spec.Name, "program", spec.Program(), "error", p.missing)
		}
		set.plugins = append(set.plugins, p)
	}
	return set
}

func (s *Set) Close() error {
	s.calls.close()
	return nil
}

func (s *Set) found() []*plugin {
	var found []*plugin
	for _, p := range s.plugins {
		if p.missing == nil {
			found = append(found, p)
		}
	}
	return found
}

func (s *Set) owner(assignee string) *plugin {
	for _, p := range s.found() {
		if _, ok := p.owns(assignee); ok {
			return p
		}
	}
	return nil
}

func callEnv(name string, settings []string) []string {
	return append(slices.Clone(settings), envAuthor+"=plugin:"+name, hooks.EnvInHook+"=1")
}
