package cli

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"slices"

	"github.com/zion-off/blanc/internal/config"
	"github.com/zion-off/blanc/internal/logging"
	"github.com/zion-off/blanc/internal/plugindist"
)

const envPrefix = "BLANC_PREFIX"

type pluginSession struct {
	repo   PluginRepo
	dir    string
	log    *slog.Logger
	cfg    config.Config
	home   string
	stderr io.Writer
	closer io.Closer
}

func (s *pluginSession) Close() error { return s.closer.Close() }

func (s *pluginSession) enabled(name string) bool {
	return slices.ContainsFunc(s.cfg.Plugins, func(p config.Plugin) bool { return p.Name == name })
}

func (s *pluginSession) entries(ctx context.Context, repo string) ([]plugindist.Entry, error) {
	listing, err := s.repo.Entries(ctx, repo, s.dir)
	if err != nil {
		s.log.ErrorContext(ctx, "plugin list failed", "repo", plugindist.SourceName(repo), "dir", s.dir, "error", err)
		return nil, fmt.Errorf("%s: %w", plugindist.SourceName(repo), err)
	}
	if listing.Truncated {
		fmt.Fprintln(s.stderr, "blanc: warning: the release list was cut short; newer plugin releases may be missing")
	}
	return listing.Entries, nil
}

func (c *Call) openLog(cfg config.Config) (*slog.Logger, io.Closer) {
	var mirror io.Writer
	if c.Global.Verbose {
		mirror = c.Env.Stderr
	}
	return logging.New(logging.Options{File: cfg.LogFile, Level: cfg.LogLevel, Mirror: mirror, Warn: c.Env.Stderr})
}

func (c *Call) openPluginSession(prefix string) (*pluginSession, error) {
	cfg, err := c.LoadConfig()
	if err != nil {
		return nil, err
	}
	writeWarnings(c.Env.Stderr, cfg.Warnings)
	home, homeErr := c.Env.home()
	dir, err := c.pluginDir(prefix, home, homeErr)
	if err != nil {
		return nil, err
	}
	log, closer := c.openLog(cfg)
	return &pluginSession{repo: c.repos(c.Env, log), dir: dir, log: log, cfg: cfg, home: home, stderr: c.Env.Stderr, closer: closer}, nil
}

func (c *Call) pluginDir(prefix, home string, homeErr error) (string, error) {
	if prefix == "" {
		prefix = c.Env.Getenv(envPrefix)
	}
	if prefix == "" {
		if homeErr != nil {
			return "", usagef("%v; pass --prefix or set %s", homeErr, envPrefix)
		}
		prefix = filepath.Join(home, ".local")
	}
	abs, err := filepath.Abs(prefix)
	if err != nil {
		return "", fmt.Errorf("resolve the prefix %q: %w", prefix, err)
	}
	return filepath.Join(abs, "bin"), nil
}

func (c *Call) displayHome() string {
	home, err := c.Env.home()
	if err != nil {
		return ""
	}
	return home
}

type pluginCatalog struct {
	byRepo  map[string][]plugindist.Entry
	origins map[string]string
}

func (c pluginCatalog) repos() []string {
	repos := make([]string, 0, len(c.byRepo))
	for repo := range c.byRepo {
		repos = append(repos, repo)
	}
	slices.Sort(repos)
	return repos
}

func (s *pluginSession) catalog(ctx context.Context, repos func(origins map[string]string) []string) (pluginCatalog, error) {
	origins, err := s.repo.Origins()
	if err != nil {
		return pluginCatalog{}, err
	}
	catalog := pluginCatalog{byRepo: map[string][]plugindist.Entry{}, origins: origins}
	for _, repo := range repos(origins) {
		if _, done := catalog.byRepo[repo]; done {
			continue
		}
		entries, err := s.entries(ctx, repo)
		if err != nil {
			return pluginCatalog{}, err
		}
		catalog.byRepo[repo] = entries
	}
	return catalog, nil
}

func knownRepos(origins map[string]string) []string {
	repos := []string{""}
	for _, repo := range origins {
		repos = append(repos, repo)
	}
	return repos
}
