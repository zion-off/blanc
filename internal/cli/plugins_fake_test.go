package cli_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/zion-off/blanc/internal/cli"
	"github.com/zion-off/blanc/internal/plugindist"
)

const acmeRepo = "zion-off/blanc-plugin-acme"

type release struct {
	name     string
	dir      string
	versions []string
}

type fakeRepo struct {
	catalogs  map[string][]release
	installed map[string]string
	origins   map[string]string
	installs  []string
	dirs      []string
	failOn    string
	listErr   error
	truncated bool
	rememberE error
}

func newFakeRepo(official ...release) *fakeRepo {
	return &fakeRepo{catalogs: map[string][]release{"": official}, installed: map[string]string{}, origins: map[string]string{}}
}

func plugin(name string, versions ...string) release {
	return release{name: name, dir: "plugins/" + name, versions: versions}
}

func (f *fakeRepo) publish(repo string, r release) { f.catalogs[repo] = append(f.catalogs[repo], r) }

func (f *fakeRepo) Entries(_ context.Context, repo, dir string) (plugindist.Listing, error) {
	f.dirs = append(f.dirs, dir)
	if f.listErr != nil {
		return plugindist.Listing{}, f.listErr
	}
	var entries []plugindist.Entry
	for _, r := range f.catalogs[repo] {
		var releases []plugindist.Plugin
		for _, v := range r.versions {
			releases = append(releases, plugindist.Plugin{Name: r.name, Dir: r.dir, Version: v})
		}
		version, installed := f.installed[r.name]
		entries = append(entries, plugindist.Entry{Plugin: releases[0], Source: repo, Releases: releases, Installed: installed, InstalledVersion: version, Path: filepath.Join(dir, "blanc-plugin-"+r.name)})
	}
	return plugindist.Listing{Entries: entries, Truncated: f.truncated}, nil
}

func (f *fakeRepo) Install(_ context.Context, p plugindist.Plugin, dir string) (string, error) {
	if p.Name == f.failOn {
		return "", errors.New("download failed: connection reset")
	}
	f.installs = append(f.installs, p.Name+"@"+p.Version)
	f.installed[p.Name] = p.Version
	return filepath.Join(dir, "blanc-plugin-"+p.Name), nil
}

func (f *fakeRepo) Origins() (map[string]string, error) {
	origins := map[string]string{}
	for k, v := range f.origins {
		origins[k] = v
	}
	return origins, nil
}

func (f *fakeRepo) Remember(name, repo string) error {
	if f.rememberE != nil {
		return f.rememberE
	}
	if repo == "" {
		delete(f.origins, name)
	} else {
		f.origins[name] = repo
	}
	return nil
}

func (h *harness) withRepo(repo cli.PluginRepo) *harness {
	h.repo = repo
	return h
}

func (h *harness) programsOnPath(names ...string) {
	bin := filepath.Join(h.home, ".local", "bin")
	for _, name := range names {
		h.writeFile(filepath.Join(bin, "blanc-plugin-"+name), "x")
	}
	h.environ = map[string]string{"PATH": bin}
}

func (h *harness) userConfigText() string {
	h.t.Helper()
	data, err := os.ReadFile(filepath.Join(h.home, "config", "blanc", "config.toml"))
	if err != nil && !os.IsNotExist(err) {
		h.t.Fatal(err)
	}
	return string(data)
}
