package session

import (
	"fmt"
	"path/filepath"
)

const (
	registryDirName = "sessions"
	projectsDirName = "projects"
)

func ConfigDir(configDir string, getenv func(string) string, home func() (string, error)) (string, error) {
	base := configDir
	if base == "" {
		base = getenv("CLAUDE_CONFIG_DIR")
	}
	if base == "" {
		userHome, err := home()
		if err != nil {
			return "", fmt.Errorf("locate the home directory: %w", err)
		}
		base = filepath.Join(userHome, ".claude")
	}
	return base, nil
}

func RegistryDir(configDir string) string { return filepath.Join(configDir, registryDirName) }

func TranscriptsDir(configDir string) string { return filepath.Join(configDir, projectsDirName) }
