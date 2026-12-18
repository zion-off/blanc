package xdg

import (
	"os"
	"path/filepath"
)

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
