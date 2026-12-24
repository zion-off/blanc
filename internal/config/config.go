package config

import (
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/hooks"
	"github.com/zion-off/blanc/internal/xdg"
)

const (
	DefaultBackend  = "sqlite"
	DefaultLogLevel = "info"
	DefaultTheme    = "auto"

	DefaultLiveWithin        = 30 * time.Minute
	DefaultAutoHideAfterDays = 1

	EnvAuthor      = "BLANC_AUTHOR"
	EnvBackend     = "BLANC_BACKEND"
	EnvLogLevel    = "BLANC_LOG_LEVEL"
	EnvLogFile     = "BLANC_LOG_FILE"
	EnvTheme       = "BLANC_THEME"
	EnvStorePrefix = "BLANC_STORE_"

	ProjectDir  = ".blanc"
	ProjectFile = "config.toml"
)

type Hook = hooks.Spec

type Activity struct {
	Show              bool
	LiveWithin        time.Duration
	Fade              bool
	AutoHideAfterDays int
}

type Config struct {
	User domain.Author
	// Author is zero unless the flag or the environment declares one.
	Author     domain.Author
	Backend    string
	Store      map[string]string
	LogLevel   slog.Level
	LogFile    string
	Theme      string
	Corners    string
	Colors     map[string]map[string]string
	Activity   Activity
	AutoScroll AutoScroll
	Views      map[string]View
	Hooks      []Hook
	Plugins    []Plugin
	Keys       map[string][]string
	Files      []string
	Warnings   []string
}

type Overrides struct {
	Author       string
	Backend      string
	StoreOptions []string
	LogLevel     string
}

type Sources struct {
	Overrides     Overrides
	Environ       []string
	Dirs          xdg.Dirs
	Cwd           string
	ReadFile      func(string) ([]byte, error)
	BuiltinStores []string
	KeyActions    []string
}

func System(overrides Overrides) Sources {
	cwd, _ := os.Getwd()
	return Sources{Overrides: overrides, Environ: os.Environ(), Dirs: xdg.System(), Cwd: cwd, ReadFile: os.ReadFile}
}

func Load(src Sources) (Config, error) {
	userPath := UserPath(src.Dirs)
	user, err := readLayer(src, userPath)
	if err != nil {
		return Config{}, err
	}
	user, warnings := user.withoutUnknownKeys(userPath, src.KeyActions)
	enabled, err := parsePlugins(user.plugins, user.plugin)
	if err != nil {
		return Config{}, describe(userPath, err)
	}
	project, projectWarnings, projectPath, err := loadProject(src, userPath)
	if err != nil {
		return Config{}, err
	}
	warnings = append(warnings, projectWarnings...)
	merged := user.overlay(project)
	env := parseEnv(src.Environ)

	person, err := domain.ParseAuthor(first(merged.user, domain.UserAuthor.String()))
	if err != nil {
		return Config{}, err
	}
	var author domain.Author
	if declared := first(src.Overrides.Author, env[EnvAuthor]); declared != "" {
		if author, err = domain.ParseAuthor(declared); err != nil {
			return Config{}, err
		}
	}
	backend := first(src.Overrides.Backend, env[EnvBackend], merged.backend, DefaultBackend)
	level, err := parseLevel(first(src.Overrides.LogLevel, env[EnvLogLevel], merged.logLevel, DefaultLogLevel))
	if err != nil {
		return Config{}, err
	}
	theme, err := parseTheme(first(env[EnvTheme], merged.theme, DefaultTheme))
	if err != nil {
		return Config{}, err
	}
	corners, err := parseCorners(first(env[EnvCorners], merged.corners, DefaultCorners))
	if err != nil {
		return Config{}, err
	}
	options, err := storeOptions(merged.store[backend], env, src.Overrides.StoreOptions)
	if err != nil {
		return Config{}, err
	}
	if err := expandStorePath(options, src.Dirs); err != nil {
		return Config{}, err
	}
	logFile, err := resolveLogFile(first(env[EnvLogFile], merged.logFile), src.Dirs)
	if err != nil {
		return Config{}, err
	}
	return Config{
		User:       person,
		Author:     author,
		Backend:    backend,
		Store:      options,
		LogLevel:   level,
		LogFile:    logFile,
		Theme:      theme,
		Corners:    corners,
		Colors:     merged.colors,
		Activity:   merged.activity.resolve(),
		AutoScroll: merged.autoScroll.resolve(),
		Views:      merged.views,
		Hooks:      merged.hooks,
		Plugins:    enabled,
		Keys:       merged.keys,
		Files:      loadedFiles(user, userPath, project, projectPath),
		Warnings:   warnings,
	}, nil
}

func storeOptions(fromFiles map[string]string, env map[string]string, flags []string) (map[string]string, error) {
	options := map[string]string{}
	for key, value := range fromFiles {
		options[key] = value
	}
	for key, value := range env {
		if rest, ok := strings.CutPrefix(key, EnvStorePrefix); ok && rest != "" {
			options[strings.ToLower(rest)] = value
		}
	}
	for _, pair := range flags {
		key, value, ok := strings.Cut(pair, "=")
		if !ok || key == "" {
			return nil, domain.Invalid("store option %q must look like key=value", pair)
		}
		options[key] = value
	}
	return options, nil
}

func loadedFiles(user layer, userPath string, project layer, projectPath string) []string {
	var files []string
	if user.present {
		files = append(files, userPath)
	}
	if project.present {
		files = append(files, projectPath)
	}
	return files
}

func parseEnv(environ []string) map[string]string {
	env := make(map[string]string, len(environ))
	for _, entry := range environ {
		if key, value, ok := strings.Cut(entry, "="); ok && strings.HasPrefix(key, "BLANC_") {
			env[key] = value
		}
	}
	return env
}

func parseLevel(name string) (slog.Level, error) {
	var level slog.Level
	if err := level.UnmarshalText([]byte(name)); err != nil {
		return 0, domain.Invalid("log level %q must be one of debug, info, warn, error", name)
	}
	return level, nil
}

func parseTheme(name string) (string, error) {
	switch name {
	case "auto", "light", "dark":
		return name, nil
	}
	return "", domain.Invalid("theme %q must be one of auto, light, dark", name)
}

func first(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func describe(path string, err error) error {
	return fmt.Errorf("%s: %w", path, err)
}
