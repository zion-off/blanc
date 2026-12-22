package main

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/zion-off/blanc/plugins/claude-code/internal/action"
	"github.com/zion-off/blanc/plugins/claude-code/internal/blanc"
	"github.com/zion-off/blanc/plugins/claude-code/internal/brief"
	"github.com/zion-off/blanc/plugins/claude-code/internal/config"
	"github.com/zion-off/blanc/plugins/claude-code/internal/dispatch"
	"github.com/zion-off/blanc/plugins/claude-code/internal/execx"
	"github.com/zion-off/blanc/plugins/claude-code/internal/inbox"
	"github.com/zion-off/blanc/plugins/claude-code/internal/process"
	"github.com/zion-off/blanc/plugins/claude-code/internal/session"
	"github.com/zion-off/blanc/plugins/claude-code/internal/terminal"
	"github.com/zion-off/blanc/plugins/claude-code/internal/text"
	"github.com/zion-off/blanc/plugins/claude-code/internal/uuid"
	"github.com/zion-off/blanc/plugins/claude-code/internal/verb"
)

const defaultBlancBin = "blanc"

func isDirectory(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func newRouter(log *slog.Logger, env config.Environment) (verb.Router, error) {
	cfg, err := config.Load(env)
	if err != nil {
		return verb.Router{}, err
	}
	configDir, err := session.ConfigDir(cfg.Session.ConfigDir, env.Getenv, env.Home)
	if err != nil {
		return verb.Router{}, err
	}
	registry := session.NewRegistry(session.RegistryDir(configDir), session.OSProber{}, log)
	transcripts := session.NewTranscripts(session.TranscriptsDir(configDir), log)
	home, err := env.Home()
	if err != nil {
		return verb.Router{}, fmt.Errorf("locate the home directory: %w", err)
	}
	shorten := func(path string) string { return text.ShortenHome(path, home) }
	expand := func(path string) string { return text.ExpandHome(path, home) }

	runner := execx.OSRunner{}
	blancBin := env.Getenv("BLANC_BIN")
	if blancBin == "" {
		blancBin = defaultBlancBin
	}
	blancClient := blanc.NewClient(blancBin, runner, log)
	renderer, err := brief.NewRenderer(os.DirFS(cfg.TemplatesDir()), cfg.Message.MaxNotes)
	if err != nil {
		return verb.Router{}, err
	}
	claude := terminal.Claude{Bin: cfg.Session.ClaudeCommand, Args: cfg.Session.ClaudeArgs}
	chosen, err := terminal.Select(cfg, []terminal.Provider{
		terminal.TmuxProvider(claude, runner, env.Getenv, log),
		terminal.BackgroundProvider(claude, runner, os.Environ, registry, terminal.DefaultPolling, log),
	}, log)
	if err != nil {
		return verb.Router{}, err
	}

	recorder := dispatch.NewDeliveryRecorder(blancClient, log)
	courier := dispatch.NewCourier(registry, inbox.SocketSender{}, uuid.New, cfg.Message.FromName, log)
	deliverer := dispatch.NewDeliverer(courier, renderer, recorder, log)
	cwd := dispatch.NewWorkingDirectory(blancClient, cfg.Session.DefaultCwd, expand)
	resumeDir := dispatch.NewResumeDirectory(transcripts, cwd, isDirectory, log)
	planner := dispatch.NewPlanner(cwd, renderer, uuid.New)
	spawner := dispatch.NewSpawner(planner, dispatch.NewLauncher(chosen, courier), blancClient, recorder, log)
	dispatcher := dispatch.NewRouter(deliverer, spawner, log)

	actions := []verb.Action{
		action.NewSendMessage(courier),
		action.NewOpenSession(registry, chosen, chosen, resumeDir, log),
	}

	router := verb.NewRouter(log, map[string]verb.Verb{
		"describe": verb.NewDescribe(version),
		"identify": verb.NewIdentify(env.Getenv, os.Getpid(), process.NewAncestry(runner), registry, log),
		"suggest":  verb.NewSuggest(registry, shorten, log),
		"event":    verb.NewEvent(dispatcher, log),
		"actions":  verb.NewActions(actions, log),
		"run":      verb.NewRun(actions, log),
	})
	if err := cfg.Unknown(); err != nil {
		return verb.Router{}, fmt.Errorf("%s: %w", cfg.Dir, err)
	}
	return router, nil
}
