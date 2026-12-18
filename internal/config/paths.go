package config

import (
	"fmt"
	"path/filepath"

	"github.com/zion-off/blanc/internal/xdg"
)

const storePathOption = "path"

func expandStorePath(options map[string]string, dirs xdg.Dirs) error {
	path, ok := options[storePathOption]
	if !ok {
		return nil
	}
	expanded, err := dirs.ExpandHome(path)
	if err != nil {
		return fmt.Errorf("store option %s: %w", storePathOption, err)
	}
	options[storePathOption] = expanded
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
