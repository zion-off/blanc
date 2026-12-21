package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"regexp"
	"syscall"
	"testing"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store"
	"github.com/zion-off/blanc/internal/store/external"
	"github.com/zion-off/blanc/internal/store/storetest"
)

const (
	childEnv    = "BLANC_STORE_CHECK_CHILD"
	scratchOpt  = "scratch_dir"
	scratchBase = "blanc-store-check-"
)

type childConfig struct {
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Options map[string]string `json:"options"`
	Verbose bool              `json:"verbose"`
}

func runChild(raw string) {
	var cfg childConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		fmt.Fprintf(os.Stderr, "blanc-store-check: bad child configuration: %v\n", err)
		os.Exit(exitFailure)
	}
	os.Unsetenv(childEnv)
	suite := cfg.suite()
	testing.Main(matchString, []testing.InternalTest{{Name: suiteName, F: suite}}, nil, nil)
}

func matchString(pattern, text string) (bool, error) { return regexp.MatchString(pattern, text) }

func (c childConfig) logger() *slog.Logger {
	if !c.Verbose {
		return slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	realStderr := os.NewFile(uintptr(syscall.Stderr), "stderr")
	return slog.New(slog.NewTextHandler(realStderr, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

func (c childConfig) suite() func(*testing.T) {
	return func(t *testing.T) { storetest.Run(t, c.backend()) }
}

func (c childConfig) backend() storetest.Backend {
	log := c.logger()
	return func(t *testing.T, builtins []domain.Status) storetest.Harness {
		scratch, err := os.MkdirTemp("", scratchBase)
		if err != nil {
			t.Fatalf("create scratch directory: %v", err)
		}
		t.Cleanup(func() { os.RemoveAll(scratch) })
		opts := store.Options{scratchOpt: scratch}
		for k, v := range c.Options {
			opts[k] = v
		}
		cfg, err := external.ConfigFromOptions(opts)
		if err != nil {
			t.Fatalf("store options: %v", err)
		}
		cfg.Args, cfg.Builtins = c.Args, builtins
		connect := func(t *testing.T) app.Store {
			st, err := external.Spawn(context.Background(), c.Command, cfg, log)
			if err != nil {
				t.Fatalf("start backend: %v", err)
			}
			return st
		}
		probe := func() (storetest.Probe, error) { return external.StartProbe(c.Command, cfg, log) }
		return storetest.Harness{Connect: connect, Probe: probe}
	}
}
