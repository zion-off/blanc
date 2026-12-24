package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/zion-off/blanc/internal/cli/render"
	"github.com/zion-off/blanc/internal/config"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/hooks"
	"github.com/zion-off/blanc/internal/theme"
)

const maskedValue = "********"

type hookView struct {
	Event   string `json:"event"`
	Status  string `json:"status"`
	Timeout string `json:"timeout"`
}

type pluginView struct {
	Name            string   `json:"name"`
	Path            string   `json:"path"`
	Timeout         string   `json:"timeout"`
	MenuTimeout     string   `json:"menu_timeout"`
	CheckTimeout    string   `json:"check_timeout"`
	Version         string   `json:"version"`
	ProtocolVersion int      `json:"protocol_version"`
	Subscribe       []string `json:"subscribe"`
	Check           []string `json:"check"`
	Identify        bool     `json:"identify"`
	Problem         string   `json:"problem"`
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
	Activity    activityView                 `json:"activity"`
	AutoScroll  autoScrollView               `json:"auto_scroll"`
	Views       map[string]viewView          `json:"views"`
	ConfigFiles []string                     `json:"config_files"`
	Hooks       []hookView                   `json:"hooks"`
	Plugins     []pluginView                 `json:"plugins"`
	Keys        map[string][]string          `json:"keys"`
	Warnings    []string                     `json:"warnings"`
}

func newConfigView(cfg config.Config, statuses []PluginStatus) configView {
	return configView{
		User:        cfg.User.String(),
		Backend:     cfg.Backend,
		Store:       maskedOptions(cfg.Store),
		LogLevel:    strings.ToLower(cfg.LogLevel.String()),
		LogFile:     cfg.LogFile,
		Theme:       cfg.Theme,
		Corners:     cfg.Corners,
		Colors:      nonNilColors(cfg.Colors),
		Activity:    newActivityView(cfg.Activity),
		AutoScroll:  newAutoScrollView(cfg.AutoScroll),
		Views:       viewViews(cfg.Views),
		ConfigFiles: nonNil(cfg.Files),
		Hooks:       hookViews(cfg.Hooks),
		Plugins:     pluginViews(statuses),
		Keys:        nonNilKeys(cfg.Keys),
		Warnings:    nonNil(cfg.Warnings),
	}
}

func maskedOptions(options map[string]string) map[string]string {
	masked := make(map[string]string, len(options))
	for key, value := range options {
		masked[key] = value
		if config.SecretOption(key) && value != "" {
			masked[key] = maskedValue
		}
	}
	return masked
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

func pluginViews(statuses []PluginStatus) []pluginView {
	views := make([]pluginView, 0, len(statuses))
	for _, s := range statuses {
		views = append(views, pluginView{
			Name: s.Name, Path: s.Path, Timeout: s.Timeout.String(), MenuTimeout: s.MenuTimeout.String(), CheckTimeout: s.CheckTimeout.String(), Version: s.Version,
			ProtocolVersion: s.ProtocolVersion, Subscribe: nonNil(s.Subscribe), Check: nonNil(s.Check), Identify: s.Identify, Problem: s.Problem,
		})
	}
	return views
}

func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

type activityView struct {
	Show              bool   `json:"show"`
	LiveWithin        string `json:"live_within"`
	Fade              bool   `json:"fade"`
	AutoHideAfterDays int    `json:"auto_hide_after_days"`
}

func newActivityView(a config.Activity) activityView {
	return activityView{Show: a.Show, LiveWithin: a.LiveWithin.String(), Fade: a.Fade, AutoHideAfterDays: a.AutoHideAfterDays}
}

func (a activityView) summary() string {
	return a.displaySummary() + "; " + a.autoHideSummary()
}

func (a activityView) displaySummary() string {
	if !a.Show {
		return "hidden"
	}
	if a.Fade {
		return "shown; live within " + a.LiveWithin + ", fading"
	}
	return "shown; live within " + a.LiveWithin
}

func (a activityView) autoHideSummary() string {
	if a.AutoHideAfterDays == 0 {
		return "auto-hide off"
	}
	return "cards hide after " + plural(a.AutoHideAfterDays, "day") + " without changes"
}

type autoScrollView struct {
	When     string   `json:"when"`
	Statuses []string `json:"statuses"`
}

func newAutoScrollView(a config.AutoScroll) autoScrollView {
	return autoScrollView{When: string(a.When), Statuses: a.Statuses}
}

func (a autoScrollView) summary() string {
	if a.When == string(domain.AutoScrollOff) {
		return "off"
	}
	past := "closed statuses"
	if a.Statuses != nil {
		past = listOrNone(a.Statuses)
	}
	return a.When + "; past " + past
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
		render.Field{Name: "Activity", Value: v.Activity.summary()},
		render.Field{Name: "Auto-scroll", Value: v.AutoScroll.summary()},
		render.Field{Name: "Config files", Value: listOrNone(v.ConfigFiles)},
		render.Field{Name: "Hooks", Value: v.hookSummary()},
	)
	fields = append(fields, v.pluginFields()...)
	for _, action := range sortedKeys(v.Keys) {
		fields = append(fields, render.Field{Name: "Keys " + action, Value: strings.Join(v.Keys[action], ", ")})
	}
	return append(append(fields, v.colorFields()...), v.viewFields()...)
}

func (v configView) pluginFields() []render.Field {
	names := make([]string, len(v.Plugins))
	fields := make([]render.Field, 0, len(v.Plugins)+1)
	for i, p := range v.Plugins {
		names[i] = p.Name
	}
	fields = append(fields, render.Field{Name: "Plugins", Value: listOrNone(names)})
	for _, p := range v.Plugins {
		fields = append(fields, render.Field{Name: "Plugin " + p.Name, Value: p.summary()})
	}
	return fields
}

func (p pluginView) summary() string {
	var parts []string
	if p.Path != "" {
		parts = append(parts, p.Path)
	}
	if p.Version != "" {
		parts = append(parts, "version "+p.Version)
	}
	if p.ProtocolVersion != 0 {
		parts = append(parts, fmt.Sprintf("protocol %d", p.ProtocolVersion))
	}
	parts = append(parts, "timeout "+p.Timeout, "menu timeout "+p.MenuTimeout, "check timeout "+p.CheckTimeout)
	if len(p.Subscribe) > 0 {
		parts = append(parts, "subscribes "+strings.Join(p.Subscribe, ", "))
	}
	if len(p.Check) > 0 {
		parts = append(parts, "checks "+strings.Join(p.Check, ", "))
	}
	if p.Identify {
		parts = append(parts, "identifies callers")
	}
	if p.Problem != "" {
		parts = append(parts, "problem: "+p.Problem)
	}
	return strings.Join(parts, "; ")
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
