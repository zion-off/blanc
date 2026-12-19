package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

type Choice struct {
	Use      string `toml:"use"`
	Fallback string `toml:"fallback"`
}

type Session struct {
	ClaudeCommand string   `toml:"claude_command"`
	ClaudeArgs    []string `toml:"claude_args"`
	DefaultCwd    string   `toml:"default_cwd"`
	ConfigDir     string   `toml:"config_dir"`
}

type Message struct {
	FromName string `toml:"from_name"`
	MaxNotes int    `toml:"max_notes"`
}

type Config struct {
	Dir       string                    `toml:"-"`
	Terminal  Choice                    `toml:"terminal"`
	Session   Session                   `toml:"session"`
	Message   Message                   `toml:"message"`
	Terminals map[string]toml.Primitive `toml:"terminals"`

	meta toml.MetaData
}

func Defaults(dir string) Config {
	return Config{
		Dir:      dir,
		Terminal: Choice{Use: "tmux", Fallback: "background"},
		Session:  Session{ClaudeCommand: "claude"},
		Message:  Message{FromName: "blanc", MaxNotes: 20000},
	}
}

func (c Config) TemplatesDir() string { return filepath.Join(c.Dir, templatesName) }

func Load(env Environment) (Config, error) {
	dir, err := env.PluginDir()
	if err != nil {
		return Config{}, err
	}
	return LoadFile(dir)
}

func LoadFile(dir string) (Config, error) {
	cfg := Defaults(dir)
	path := filepath.Join(dir, fileName)
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("read %s: %w", path, err)
	}
	meta, err := toml.Decode(string(raw), &cfg)
	if err != nil {
		return Config{}, fmt.Errorf("parse %s: %w", path, err)
	}
	cfg.meta = meta
	return cfg, nil
}

func (c Config) Section(name string) Section {
	prim, ok := c.Terminals[name]
	return Section{name: name, meta: c.meta, primitive: prim, present: ok}
}

func (c Config) Unknown() error {
	var keys []string
	for _, key := range c.meta.Undecoded() {
		keys = append(keys, key.String())
	}
	if len(keys) == 0 {
		return nil
	}
	return fmt.Errorf("unknown configuration keys: %s", strings.Join(keys, ", "))
}

type Section struct {
	name      string
	meta      toml.MetaData
	primitive toml.Primitive
	present   bool
}

func (s Section) Decode(into any) error {
	if !s.present {
		return nil
	}
	if err := s.meta.PrimitiveDecode(s.primitive, into); err != nil {
		return fmt.Errorf("terminals.%s: %w", s.name, err)
	}
	return nil
}
