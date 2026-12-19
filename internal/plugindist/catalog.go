package plugindist

import (
	"regexp"
	"slices"
	"strings"

	"github.com/zion-off/blanc/internal/plugins"
)

const checksumsAsset = "checksums.txt"

var (
	tagPattern   = regexp.MustCompile(`^(?:(.+)/)?v([0-9]+\.[0-9]+\.[0-9]+)$`)
	assetPattern = regexp.MustCompile(`^` + regexp.QuoteMeta(plugins.ProgramPrefix) + `([a-z][a-z0-9-]*)_([0-9]+\.[0-9]+\.[0-9]+)_([a-z0-9]+)_([a-z0-9]+)\.tar\.gz$`)
)

type Plugin struct {
	Name        string
	Dir         string
	Version     string
	ArchiveName string
	Archive     string
	Checksums   string
}

func (p Plugin) Program() string { return plugins.ProgramPrefix + p.Name }

func Catalog(releases []Release, goos, goarch string) []Plugin {
	var catalog []Plugin
	for _, r := range releases {
		if r.Draft || r.Prerelease {
			continue
		}
		p, ok := pluginOf(r, goos, goarch)
		if !ok || slices.ContainsFunc(catalog, func(known Plugin) bool { return known.Name == p.Name && known.Version == p.Version }) {
			continue
		}
		catalog = append(catalog, p)
	}
	slices.SortFunc(catalog, func(a, b Plugin) int {
		if byName := strings.Compare(a.Name, b.Name); byName != 0 {
			return byName
		}
		return compareVersions(b.Version, a.Version)
	})
	return catalog
}

func pluginOf(r Release, goos, goarch string) (Plugin, bool) {
	tag := tagPattern.FindStringSubmatch(r.Tag)
	if tag == nil {
		return Plugin{}, false
	}
	var p Plugin
	var checksums string
	for _, a := range r.Assets {
		if a.Name == checksumsAsset {
			checksums = a.URL
		}
		m := assetPattern.FindStringSubmatch(a.Name)
		if m == nil || m[2] != tag[2] || m[3] != goos || m[4] != goarch || plugins.ValidateName(m[1]) != nil {
			continue
		}
		p = Plugin{Name: m[1], Dir: tag[1], Version: tag[2], ArchiveName: a.Name, Archive: a.URL}
	}
	if p.Name == "" || checksums == "" {
		return Plugin{}, false
	}
	p.Checksums = checksums
	return p, true
}

func compareVersions(a, b string) int {
	av, aok := parseVersion(a)
	bv, bok := parseVersion(b)
	if !aok || !bok {
		return strings.Compare(a, b)
	}
	return av.compare(bv)
}
