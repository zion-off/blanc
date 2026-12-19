package plugins

import (
	"log/slog"
	"os/exec"
	"slices"

	"github.com/zion-off/blanc/internal/hooks"
)

const (
	EnvBin    = "BLANC_BIN"
	envAuthor = "BLANC_AUTHOR"
)

type Settings struct {
	Env []string
}

type Set struct {
	plugins []*plugin
}

func NewSet(specs []Spec, settings Settings, log *slog.Logger) *Set {
	return newSet(specs, settings, log, processExecutor{}, exec.LookPath)
}

func newSet(specs []Spec, settings Settings, log *slog.Logger, exec executor, lookPath func(string) (string, error)) *Set {
	log = log.With("component", "plugins")
	set := &Set{plugins: make([]*plugin, 0, len(specs))}
	for _, spec := range specs {
		p := &plugin{spec: spec, exec: exec, log: log, env: callEnv(spec.Name, settings.Env)}
		p.path, p.missing = lookPath(spec.Program())
		if p.missing != nil {
			log.Warn("plugin not found", "plugin", spec.Name, "program", spec.Program(), "error", p.missing)
		}
		set.plugins = append(set.plugins, p)
	}
	return set
}

func callEnv(name string, settings []string) []string {
	return append(slices.Clone(settings), envAuthor+"=plugin:"+name, hooks.EnvInHook+"=1")
}
