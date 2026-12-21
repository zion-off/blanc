package external

import (
	"strconv"
	"time"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store"
)

const (
	OptionCommand        = "command"
	OptionMaxRestarts    = "max_restarts"
	OptionRequestTimeout = "request_timeout"
)

const (
	NoRestarts = -1
	NoTimeout  = time.Duration(-1)

	defaultHandshakeTimeout = 10 * time.Second
	defaultShutdownGrace    = 3 * time.Second
	defaultSlowRequest      = time.Second
	defaultRequestTimeout   = 30 * time.Second
	defaultMaxRestarts      = 5
	initialBackoff          = 100 * time.Millisecond
	maxBackoff              = 3 * time.Second
)

type Config struct {
	Options store.Options
	// Builtins are the built-in statuses sent in initialize.
	Builtins         []domain.Status
	Args             []string
	HandshakeTimeout time.Duration
	ShutdownGrace    time.Duration
	SlowRequest      time.Duration
	RequestTimeout   time.Duration
	MaxRestarts      int
}

func (c Config) withDefaults() Config {
	if c.HandshakeTimeout <= 0 {
		c.HandshakeTimeout = defaultHandshakeTimeout
	}
	if c.ShutdownGrace <= 0 {
		c.ShutdownGrace = defaultShutdownGrace
	}
	if c.SlowRequest <= 0 {
		c.SlowRequest = defaultSlowRequest
	}
	switch {
	case c.RequestTimeout == 0:
		c.RequestTimeout = defaultRequestTimeout
	case c.RequestTimeout < 0:
		c.RequestTimeout = 0
	}
	switch {
	case c.MaxRestarts == 0:
		c.MaxRestarts = defaultMaxRestarts
	case c.MaxRestarts < 0:
		c.MaxRestarts = 0
	}
	return c
}

func ConfigFromOptions(opts store.Options) (Config, error) {
	forwarded := make(store.Options, len(opts))
	for key, value := range opts {
		switch key {
		case OptionCommand, OptionMaxRestarts, OptionRequestTimeout:
		default:
			forwarded[key] = value
		}
	}
	cfg := Config{Options: forwarded}
	if raw := opts[OptionMaxRestarts]; raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			return Config{}, domain.Invalid("store option %s=%q must be a non-negative integer (0 disables restarts)", OptionMaxRestarts, raw)
		}
		cfg.MaxRestarts = n
		if n == 0 {
			cfg.MaxRestarts = NoRestarts
		}
	}
	if raw := opts[OptionRequestTimeout]; raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil || d < 0 {
			return Config{}, domain.Invalid("store option %s=%q must be a non-negative duration such as 30s (0 disables the timeout)", OptionRequestTimeout, raw)
		}
		cfg.RequestTimeout = d
		if d == 0 {
			cfg.RequestTimeout = NoTimeout
		}
	}
	return cfg, nil
}
