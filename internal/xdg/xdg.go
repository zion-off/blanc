package xdg

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

var errNoHome = errors.New("home directory is not known")

type Dirs struct {
	Getenv func(string) string
	Home   func() (string, error)
}

func System() Dirs {
	return Dirs{Getenv: os.Getenv, Home: os.UserHomeDir}
}

func (d Dirs) ConfigHome() string { return d.resolve("XDG_CONFIG_HOME", ".config") }

func (d Dirs) DataHome() string { return d.resolve("XDG_DATA_HOME", filepath.Join(".local", "share")) }

func (d Dirs) StateHome() string {
	return d.resolve("XDG_STATE_HOME", filepath.Join(".local", "state"))
}

func (d Dirs) ExpandHome(path string) (string, error) {
	rest, ok := homeRelative(path)
	if !ok {
		return path, nil
	}
	home, err := d.Home()
	if err == nil && home == "" {
		err = errNoHome
	}
	if err != nil {
		return "", fmt.Errorf("expand %s: %w", path, err)
	}
	return filepath.Join(home, rest), nil
}

func homeRelative(path string) (string, bool) {
	if path == "~" {
		return "", true
	}
	if len(path) > 1 && path[0] == '~' && os.IsPathSeparator(path[1]) {
		return path[2:], true
	}
	return "", false
}

func (d Dirs) resolve(variable, fallback string) string {
	if dir := d.Getenv(variable); filepath.IsAbs(dir) {
		return dir
	}
	home, err := d.Home()
	if err != nil || home == "" {
		return filepath.Join(os.TempDir(), fallback)
	}
	return filepath.Join(home, fallback)
}
