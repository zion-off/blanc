package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/zion-off/blanc/internal/cli/render"
	"github.com/zion-off/blanc/internal/config"
	"github.com/zion-off/blanc/internal/hooks"
	"github.com/zion-off/blanc/internal/theme"
)

const maskedValue = "********"

var secretMarkers = []string{"password", "secret", "token", "key"}

type hookView struct {
	Event   string `json:"event"`
	Status  string `json:"status"`
	Timeout string `json:"timeout"`
}

type viewView struct {
	All       bool     `json:"all"`
	Lists     []string `json:"lists"`
	Maximized string   `json:"maximized"`
}

type configView struct {
	User        string                       `json:"user"`
	Backend     string                       `json:"backend"`
	Store       map[string]string            `json:"store"`
	LogLevel    string                       `json:"log_level"`
	LogFile     string                       `json:"log_file"`
	Theme       string                       `json:"theme"`
	Corners     string                       `json:"corners"`
	Colors      map[string]map[string]string `json:"colors"`
	Views       map[string]viewView          `json:"views"`
	ConfigFiles []string                     `json:"config_files"`
	Hooks       []hookView                   `json:"hooks"`
	Keys        map[string][]string          `json:"keys"`
	Warnings    []string                     `json:"warnings"`
}

func newConfigView(cfg config.Config) configView {
	return configView{
		User:        cfg.User.String(),
		Backend:     cfg.Backend,
		Store:       maskedOptions(cfg.Store),
		LogLevel:    strings.ToLower(cfg.LogLevel.String()),
		LogFile:     cfg.LogFile,
		Theme:       cfg.Theme,
		Corners:     cfg.Corners,
		Colors:      nonNilColors(cfg.Colors),
		Views:       viewViews(cfg.Views),
		ConfigFiles: nonNil(cfg.Files),
		Hooks:       hookViews(cfg.Hooks),
		Keys:        nonNilKeys(cfg.Keys),
		Warnings:    nonNil(cfg.Warnings),
	}
}

func maskedOptions(options map[string]string) map[string]string {
	masked := make(map[string]string, len(options))
	for key, value := range options {
		masked[key] = value
		if isSecretKey(key) && value != "" {
			masked[key] = maskedValue
		}
	}
	return masked
}

func isSecretKey(key string) bool {
	lower := strings.ToLower(key)
	for _, marker := range secretMarkers {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func hookViews(specs []config.Hook) []hookView {
	views := make([]hookView, 0, len(specs))
	for _, h := range specs {
		timeout := h.Timeout
		if timeout == 0 {
			timeout = hooks.DefaultTimeout
		}
		views = append(views, hookView{Event: h.Event, Status: h.Status, Timeout: timeout.String()})
	}
	return views
}

func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func nonNilKeys(keys map[string][]string) map[string][]string {
	if keys == nil {
		return map[string][]string{}
	}
	return keys
}

func (v configView) fields() []render.Field {
	fields := []render.Field{{Name: "User", Value: v.User}, {Name: "Backend", Value: v.Backend}}
	for _, key := range sortedKeys(v.Store) {
		fields = append(fields, render.Field{Name: "Store " + key, Value: v.Store[key]})
	}
	fields = append(fields,
		render.Field{Name: "Log level", Value: v.LogLevel},
		render.Field{Name: "Log file", Value: v.LogFile},
		render.Field{Name: "Theme", Value: v.Theme},
		render.Field{Name: "Corners", Value: v.Corners},
		render.Field{Name: "Config files", Value: listOrNone(v.ConfigFiles)},
		render.Field{Name: "Hooks", Value: v.hookSummary()},
	)
	for _, action := range sortedKeys(v.Keys) {
		fields = append(fields, render.Field{Name: "Keys " + action, Value: strings.Join(v.Keys[action], ", ")})
	}
	return append(append(fields, v.colorFields()...), v.viewFields()...)
}

func (v configView) colorFields() []render.Field {
	var fields []render.Field
	for _, variant := range sortedKeys(v.Colors) {
		for _, token := range orderedTokens(v.Colors[variant]) {
			fields = append(fields, render.Field{Name: "Colors " + variant + "." + token, Value: v.Colors[variant][token]})
		}
	}
	return fields
}

func (v configView) viewFields() []render.Field {
	fields := make([]render.Field, 0, len(v.Views))
	for _, name := range sortedKeys(v.Views) {
		fields = append(fields, render.Field{Name: "View " + name, Value: v.Views[name].summary()})
	}
	return fields
}

func (v viewView) summary() string {
	lists := "all"
	if !v.All {
		lists = strings.Join(v.Lists, ", ")
	}
	if v.Maximized != "" {
		return lists + "; maximized " + v.Maximized
	}
	return lists
}

func orderedTokens(colors map[string]string) []string {
	ordered := make([]string, 0, len(colors))
	for _, token := range theme.Tokens() {
		if _, ok := colors[token]; ok {
			ordered = append(ordered, token)
		}
	}
	return ordered
}

func nonNilColors(colors map[string]map[string]string) map[string]map[string]string {
	if colors == nil {
		return map[string]map[string]string{}
	}
	return colors
}

func viewViews(views map[string]config.View) map[string]viewView {
	out := make(map[string]viewView, len(views))
	for name, view := range views {
		out[name] = viewView{All: view.All, Lists: nonNil(view.Lists), Maximized: view.Maximized}
	}
	return out
}

func (v configView) hookSummary() string {
	if len(v.Hooks) == 0 {
		return "0"
	}
	events := make([]string, len(v.Hooks))
	for i, h := range v.Hooks {
		events[i] = h.Event
	}
	return fmt.Sprintf("%d (%s)", len(v.Hooks), strings.Join(events, ", "))
}

func listOrNone(values []string) string {
	if len(values) == 0 {
		return "none"
	}
	return strings.Join(values, ", ")
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
