package cli

import (
	"os"
	"path/filepath"
)

type pluginReport struct {
	home string
}

func (r pluginReport) shown(path string) string {
	if r.home != "" {
		if rel, err := filepath.Rel(r.home, path); err == nil && filepath.IsLocal(rel) {
			return "~/" + filepath.ToSlash(rel)
		}
	}
	return path
}

func lookPath(path, program string) (dir string, found bool) {
	for _, entry := range filepath.SplitList(path) {
		if entry == "" {
			continue
		}
		if info, err := os.Stat(filepath.Join(entry, program)); err == nil && !info.IsDir() {
			return entry, true
		}
	}
	return "", false
}
