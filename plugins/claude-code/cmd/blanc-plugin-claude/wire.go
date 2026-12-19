package main

import (
	"fmt"
	"log/slog"

	"github.com/zion-off/blanc/plugins/claude-code/internal/config"
	"github.com/zion-off/blanc/plugins/claude-code/internal/session"
	"github.com/zion-off/blanc/plugins/claude-code/internal/text"
	"github.com/zion-off/blanc/plugins/claude-code/internal/verb"
)

func newRouter(log *slog.Logger, env config.Environment) (verb.Router, error) {
	cfg, err := config.Load(env)
	if err != nil {
		return verb.Router{}, err
	}
	registryDir, err := session.RegistryDir(cfg.Session.ConfigDir, env.Getenv, env.Home)
	if err != nil {
		return verb.Router{}, err
	}
	registry := session.NewRegistry(registryDir, session.OSProber{}, log)
	home, err := env.Home()
	if err != nil {
		return verb.Router{}, fmt.Errorf("locate the home directory: %w", err)
	}
	shorten := func(path string) string { return text.ShortenHome(path, home) }

	router := verb.NewRouter(log, map[string]verb.Verb{
		"describe": verb.NewDescribe(version),
		"suggest":  verb.NewSuggest(registry, shorten, log),
	})
	if err := cfg.Unknown(); err != nil {
		return verb.Router{}, fmt.Errorf("%s: %w", cfg.Dir, err)
	}
	return router, nil
}
