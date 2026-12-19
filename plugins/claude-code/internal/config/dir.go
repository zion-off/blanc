package config

import (
	"fmt"
	"path/filepath"
)

const (
	pluginDirName = "claude-code"
	fileName      = "config.toml"
	templatesName = "templates"
)

type Environment struct {
	Getenv func(string) string
	Home   func() (string, error)
}

func (e Environment) configHome() (string, error) {
	if dir := e.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return dir, nil
	}
	home, err := e.Home()
	if err != nil {
		return "", fmt.Errorf("locate the home directory: %w", err)
	}
	return filepath.Join(home, ".config"), nil
}

func (e Environment) PluginDir() (string, error) {
	base, err := e.configHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "blanc", "plugins", pluginDirName), nil
}
