package config

import (
	"fmt"
	"maps"
	"slices"

	"github.com/zion-off/blanc/internal/store"
)

type layer struct {
	present    bool
	user       string
	backend    string
	logLevel   string
	logFile    string
	theme      string
	corners    string
	colors     map[string]map[string]string
	activity   activityLayer
	autoScroll AutoScroll
	views      map[string]View
	store      map[string]map[string]string
	keys       map[string][]string
	hooks      []Hook
	plugins    any
	plugin     any
}

func (base layer) overlay(top layer) layer {
	merged := layer{
		present:    base.present || top.present,
		user:       first(top.user, base.user),
		backend:    first(top.backend, base.backend),
		logLevel:   first(top.logLevel, base.logLevel),
		logFile:    first(top.logFile, base.logFile),
		theme:      first(top.theme, base.theme),
		corners:    first(top.corners, base.corners),
		colors:     mergeColors(base.colors, top.colors),
		activity:   base.activity.overlay(top.activity),
		autoScroll: base.autoScroll.overlay(top.autoScroll),
		views:      mergeViews(base.views, top.views),
		store:      map[string]map[string]string{},
		keys:       map[string][]string{},
		hooks:      slices.Concat(base.hooks, top.hooks),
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

func (l layer) restrictedForProject(path string, builtinStores []string) (layer, []string) {
	var warnings []string
	if l.user != "" {
		warnings = append(warnings, fmt.Sprintf("%s: ignored user; your name is only read from the user config", path))
		l.user = ""
	}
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
	if l.plugins != nil || l.plugin != nil {
		warnings = append(warnings, fmt.Sprintf("%s: ignored plugins; plugins run programs and are only read from the user config", path))
		l.plugins, l.plugin = nil, nil
	}
	for _, backend := range slices.Sorted(maps.Keys(l.store)) {
		if !slices.Contains(builtinStores, backend) {
			warnings = append(warnings, fmt.Sprintf("%s: ignored store.%s; external backends run programs and may hold credentials, so they are only configured from the user config", path, backend))
			delete(l.store, backend)
		}
	}
	return l, warnings
}

func (l layer) withoutUnknownKeys(path string, actions []string) (layer, []string) {
	if len(actions) == 0 {
		return l, nil
	}
	var warnings []string
	for _, action := range slices.Sorted(maps.Keys(l.keys)) {
		if !slices.Contains(actions, action) {
			warnings = append(warnings, fmt.Sprintf("%s: ignored keys.%s; it is not an action of the interactive view, run 'blanc keys' to see the valid actions", path, action))
			delete(l.keys, action)
		}
	}
	return l, warnings
}
