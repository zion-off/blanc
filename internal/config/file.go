package config

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/zion-off/blanc/internal/domain"
)

type fileHook struct {
	Event   string `toml:"event"`
	Status  string `toml:"status"`
	Run     string `toml:"run"`
	Timeout string `toml:"timeout"`
}

type fileConfig struct {
	User       string                       `toml:"user"`
	Backend    string                       `toml:"backend"`
	LogLevel   string                       `toml:"log_level"`
	LogFile    string                       `toml:"log_file"`
	Theme      string                       `toml:"theme"`
	Corners    string                       `toml:"corners"`
	Colors     map[string]map[string]string `toml:"colors"`
	Activity   fileActivity                 `toml:"activity"`
	AutoScroll fileAutoScroll               `toml:"auto_scroll"`
	Views      map[string]fileView          `toml:"view"`
	Store      map[string]map[string]any    `toml:"store"`
	Keys       map[string]any               `toml:"keys"`
	Hooks      []fileHook                   `toml:"hook"`
	Plugins    any                          `toml:"plugins"`
	Plugin     any                          `toml:"plugin"`
}

func readLayer(src Sources, path string) (layer, error) {
	data, err := src.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return layer{}, nil
	}
	if err != nil {
		return layer{}, fmt.Errorf("read config %s: %w", path, err)
	}
	var raw fileConfig
	if err := toml.Unmarshal(data, &raw); err != nil {
		return layer{}, fmt.Errorf("parse config %s: %w", path, err)
	}
	l, err := raw.toLayer()
	if err != nil {
		return layer{}, describe(path, err)
	}
	return l, nil
}

func (f fileConfig) toLayer() (layer, error) {
	if err := validateUser(f.User); err != nil {
		return layer{}, err
	}
	keys, err := parseKeys(f.Keys)
	if err != nil {
		return layer{}, err
	}
	hooks, err := parseHooks(f.Hooks)
	if err != nil {
		return layer{}, err
	}
	colors, err := parseColors(f.Colors)
	if err != nil {
		return layer{}, err
	}
	activity, err := parseActivity(f.Activity)
	if err != nil {
		return layer{}, err
	}
	autoScroll, err := parseAutoScroll(f.AutoScroll)
	if err != nil {
		return layer{}, err
	}
	views, err := parseViews(f.Views)
	if err != nil {
		return layer{}, err
	}
	if f.Corners != "" {
		if _, err := parseCorners(f.Corners); err != nil {
			return layer{}, err
		}
	}
	store := make(map[string]map[string]string, len(f.Store))
	for backend, options := range f.Store {
		store[backend] = make(map[string]string, len(options))
		for key, value := range options {
			store[backend][key] = fmt.Sprint(value)
		}
	}
	return layer{
		present:    true,
		user:       f.User,
		backend:    f.Backend,
		logLevel:   f.LogLevel,
		logFile:    f.LogFile,
		theme:      f.Theme,
		corners:    f.Corners,
		colors:     colors,
		activity:   activity,
		autoScroll: autoScroll,
		views:      views,
		store:      store,
		keys:       keys,
		hooks:      hooks,
		plugins:    f.Plugins,
		plugin:     f.Plugin,
	}, nil
}

func validateUser(name string) error {
	if name == "" {
		return nil
	}
	if _, err := domain.ParseAuthor(name); err != nil {
		return fmt.Errorf("user: %w", err)
	}
	return nil
}

func parseKeys(raw map[string]any) (map[string][]string, error) {
	keys := make(map[string][]string, len(raw))
	for action, value := range raw {
		switch v := value.(type) {
		case string:
			keys[action] = []string{v}
		case []any:
			for _, item := range v {
				s, ok := item.(string)
				if !ok {
					return nil, domain.Invalid("keys.%s must be a string or a list of strings", action)
				}
				keys[action] = append(keys[action], s)
			}
		default:
			return nil, domain.Invalid("keys.%s must be a string or a list of strings", action)
		}
	}
	return keys, nil
}

func parseHooks(raw []fileHook) ([]Hook, error) {
	parsed := make([]Hook, 0, len(raw))
	for i, h := range raw {
		hook := Hook{Event: h.Event, Status: h.Status, Run: h.Run}
		if h.Timeout != "" {
			d, err := time.ParseDuration(h.Timeout)
			if err != nil {
				return nil, domain.Invalid("hook #%d: timeout %q is not a duration such as 5s or 1m", i+1, h.Timeout)
			}
			hook.Timeout = d
		}
		if err := hook.Validate(); err != nil {
			return nil, fmt.Errorf("hook #%d: %w", i+1, err)
		}
		parsed = append(parsed, hook)
	}
	return parsed, nil
}

func loadProject(src Sources, userPath string) (layer, []string, string, error) {
	path := findProjectFile(src, userPath)
	if path == "" {
		return layer{}, nil, "", nil
	}
	l, err := readLayer(src, path)
	if err != nil {
		return layer{}, nil, "", err
	}
	l, warnings := l.restrictedForProject(path, src.BuiltinStores)
	l, keyWarnings := l.withoutUnknownKeys(path, src.KeyActions)
	return l, append(warnings, keyWarnings...), path, nil
}

func findProjectFile(src Sources, userPath string) string {
	if src.Cwd == "" {
		return ""
	}
	for dir := src.Cwd; ; dir = filepath.Dir(dir) {
		candidate := filepath.Join(dir, ProjectDir, ProjectFile)
		if candidate != userPath {
			if _, err := src.ReadFile(candidate); err == nil {
				return candidate
			}
		}
		if dir == filepath.Dir(dir) {
			return ""
		}
	}
}
