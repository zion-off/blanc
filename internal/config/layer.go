package config

import (
	"fmt"
	"slices"

	"github.com/zion-off/blanc/internal/store"
)

type layer struct {
	present  bool
	backend  string
	logLevel string
	logFile  string
	theme    string
	corners  string
	colors   map[string]map[string]string
	views    map[string]View
	store    map[string]map[string]string
	keys     map[string][]string
	hooks    []Hook
}

func (base layer) overlay(top layer) layer {
	merged := layer{
		present:  base.present || top.present,
		backend:  first(top.backend, base.backend),
		logLevel: first(top.logLevel, base.logLevel),
		logFile:  first(top.logFile, base.logFile),
		theme:    first(top.theme, base.theme),
		corners:  first(top.corners, base.corners),
		colors:   mergeColors(base.colors, top.colors),
		views:    mergeViews(base.views, top.views),
		store:    map[string]map[string]string{},
		keys:     map[string][]string{},
		hooks:    slices.Concat(base.hooks, top.hooks),
	}
	for _, l := range []layer{base, top} {
		for backend, options := range l.store {
			if merged.store[backend] == nil {
				merged.store[backend] = map[string]string{}
			}
			for k, v := range options {
				merged.store[backend][k] = v
			}
		}
		for action, keys := range l.keys {
			merged.keys[action] = keys
		}
	}
	return merged
}

func (l layer) restrictedForProject(path string) (layer, []string) {
	var warnings []string
	if l.backend != "" && !store.IsBareName(l.backend) {
		warnings = append(warnings, fmt.Sprintf("%s: ignored backend %q; backend names must resolve on PATH and only the user config may set commands", path, l.backend))
		l.backend = ""
	}
	if len(l.hooks) > 0 {
		warnings = append(warnings, fmt.Sprintf("%s: ignored %d hook(s); hooks run commands and are only read from the user config", path, len(l.hooks)))
		l.hooks = nil
	}
	if l.logFile != "" {
		warnings = append(warnings, fmt.Sprintf("%s: ignored log_file; it is only read from the user config", path))
		l.logFile = ""
	}
	for backend, options := range l.store {
		if _, ok := options["command"]; ok {
			warnings = append(warnings, fmt.Sprintf("%s: ignored store.%s.command; backend programs are only read from the user config", path, backend))
			delete(options, "command")
		}
	}
	return l, warnings
}
