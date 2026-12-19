package plugindist

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/zion-off/blanc/internal/plugins"
)

type Status int

const (
	StatusNotInstalled Status = iota
	StatusCurrent
	StatusOutdated
	StatusAhead
	StatusUnknown
)

func (s Status) String() string {
	switch s {
	case StatusCurrent:
		return "up to date"
	case StatusOutdated:
		return "update available"
	case StatusAhead:
		return "newer than the release"
	case StatusUnknown:
		return "unknown version"
	}
	return "not installed"
}

type Entry struct {
	Plugin
	Source           string
	Releases         []Plugin
	Installed        bool
	InstalledVersion string
	Path             string
}

func (e Entry) Status() Status {
	installed, known := parseVersion(e.InstalledVersion)
	latest, _ := parseVersion(e.Version)
	switch {
	case !e.Installed:
		return StatusNotInstalled
	case !known:
		return StatusUnknown
	}
	switch installed.compare(latest) {
	case 0:
		return StatusCurrent
	case 1:
		return StatusAhead
	}
	return StatusOutdated
}

func (e Entry) UpToDate() bool {
	status := e.Status()
	return status == StatusCurrent || status == StatusAhead
}

func (e Entry) Release(version string) (Plugin, bool) {
	i := slices.IndexFunc(e.Releases, func(p Plugin) bool { return p.Version == version })
	if i < 0 {
		return Plugin{}, false
	}
	return e.Releases[i], true
}

func (e Entry) Versions() []string {
	versions := make([]string, len(e.Releases))
	for i, p := range e.Releases {
		versions[i] = p.Version
	}
	return versions
}

type Prober struct {
	log *slog.Logger
}

func NewProber(log *slog.Logger) *Prober { return &Prober{log: logger(log)} }

func (p *Prober) Probe(ctx context.Context, dir string, releases []Plugin) Entry {
	name := releases[0].Name
	entry := Entry{Plugin: releases[0], Releases: releases, Path: filepath.Join(dir, releases[0].Program())}
	info, err := os.Stat(entry.Path)
	switch {
	case os.IsNotExist(err):
		return entry
	case err != nil:
		p.log.WarnContext(ctx, "installed plugin not readable", "plugin", name, "path", entry.Path, "error", err)
		return entry
	case info.IsDir():
		return entry
	}
	entry.Installed = true
	described, err := plugins.Describe(ctx, entry.Path, []string{EnvToken + "="}, p.log)
	switch {
	case err != nil:
		p.log.WarnContext(ctx, "installed plugin version unknown", "plugin", name, "path", entry.Path, "error", err)
	case !described.Supported():
		p.log.WarnContext(ctx, "installed plugin speaks a protocol blanc does not", "plugin", name, "path", entry.Path, "protocol_version", described.ProtocolVersion)
	default:
		entry.InstalledVersion = strings.TrimSpace(described.Version)
		p.log.DebugContext(ctx, "installed plugin found", "plugin", name, "path", entry.Path, "version", entry.InstalledVersion)
	}
	return entry
}
