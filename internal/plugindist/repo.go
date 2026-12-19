package plugindist

import (
	"context"
	"fmt"
	"log/slog"
	"runtime"
)

type ReleaseSource interface {
	Releases(ctx context.Context) (ReleaseList, error)
}

type SourceFactory func(repo string) ReleaseSource

type Listing struct {
	Entries   []Entry
	Truncated bool
}

type Repo struct {
	*Installer
	origins  *Origins
	releases SourceFactory
	prober   *Prober
	goos     string
	goarch   string
	log      *slog.Logger
}

func NewRepo(endpoint Endpoint, originsPath string, log *slog.Logger) *Repo {
	releases := func(repo string) ReleaseSource { return NewReleaseClient(endpoint.WithRepo(repo), log) }
	return newRepo(releases, NewInstaller(NewDownloader(endpoint, log), log), NewOrigins(originsPath), log, runtime.GOOS, runtime.GOARCH)
}

func newRepo(releases SourceFactory, installer *Installer, origins *Origins, log *slog.Logger, goos, goarch string) *Repo {
	return &Repo{Installer: installer, origins: origins, releases: releases, prober: NewProber(log), goos: goos, goarch: goarch, log: logger(log)}
}

func (r *Repo) Origins() (map[string]string, error) { return r.origins.Load() }

func (r *Repo) Remember(name, repo string) error { return r.origins.Set(name, repo) }

func (r *Repo) Entries(ctx context.Context, repo, dir string) (Listing, error) {
	list, err := r.releases(repo).Releases(ctx)
	if err != nil {
		return Listing{}, err
	}
	catalog := Catalog(list.Releases, r.goos, r.goarch)
	if len(catalog) == 0 {
		return Listing{}, fmt.Errorf("%s publishes no plugin for %s %s", SourceName(repo), r.goos, r.goarch)
	}
	var entries []Entry
	for start := 0; start < len(catalog); {
		end := start
		for end < len(catalog) && catalog[end].Name == catalog[start].Name {
			end++
		}
		entry := r.prober.Probe(ctx, dir, catalog[start:end])
		entry.Source = repo
		entries = append(entries, entry)
		start = end
	}
	r.log.DebugContext(ctx, "plugins listed", "repo", SourceName(repo), "dir", dir, "available", len(entries), "truncated", list.Truncated)
	return Listing{Entries: entries, Truncated: list.Truncated}, nil
}

func SourceName(repo string) string {
	if repo == "" {
		return Repository
	}
	return repo
}
