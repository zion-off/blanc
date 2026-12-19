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
	pending sync.WaitGroup
}

func NewSet(specs []Spec, settings Settings, log *slog.Logger) *Set {
	return newSet(specs, settings, log, processExecutor{}, exec.LookPath)
}

func newSet(specs []Spec, settings Settings, log *slog.Logger, exec executor, lookPath func(string) (string, error)) *Set {
	log = log.With("component", "plugins")
	cache := newCache(settings.StateDir, log)
	set := &Set{plugins: make([]*plugin, 0, len(specs)), log: log}
	for _, spec := range specs {
		p := &plugin{spec: spec, exec: exec, cache: cache, log: log, env: callEnv(spec.Name, settings.Env), pending: &set.pending}
		p.path, p.missing = lookPath(spec.Program())
		if p.missing != nil {
			log.Warn("plugin not found", "plugin", spec.Name, "program", spec.Program(), "error", p.missing)
		}
		set.plugins = append(set.plugins, p)
	}
	return set
}

func (s *Set) Close() error {
	s.pending.Wait()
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
