package sqlite

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
)

func missingDirs(dir string) []string {
	var missing []string
	for {
		if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
			return missing
		}
		missing = append(missing, dir)
		parent := filepath.Dir(dir)
		if parent == dir {
			return missing
		}
		dir = parent
	}
}

func removeDirs(dirs []string, log *slog.Logger) {
	for _, dir := range dirs {
		if err := os.Remove(dir); err != nil && !errors.Is(err, fs.ErrNotExist) {
			log.Warn("keeping data directory created by a failed open", "dir", dir, "error", err)
			return
		}
	}
	if len(dirs) > 0 {
		log.Info("removed data directories created by a failed open", "dirs", dirs)
	}
}
