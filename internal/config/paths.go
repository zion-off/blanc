package config

import (
	"fmt"
	"path/filepath"

	"github.com/zion-off/blanc/internal/store"
	"github.com/zion-off/blanc/internal/xdg"
)

func expandStorePath(options map[string]string, dirs xdg.Dirs) error {
	path, ok := options[store.OptionPath]
	if !ok {
		return nil
	}
	expanded, err := dirs.ExpandHome(path)
	if err != nil {
		return fmt.Errorf("store option %s: %w", store.OptionPath, err)
	}
	options[store.OptionPath] = expanded
	return nil
}

func resolveLogFile(configured string, dirs xdg.Dirs) (string, error) {
	path := first(configured, filepath.Join(dirs.StateHome(), "blanc", "blanc.log"))
	expanded, err := dirs.ExpandHome(path)
	if err != nil {
		return "", fmt.Errorf("log_file: %w", err)
	}
	return expanded, nil
}
