package cli

import (
	"github.com/spf13/pflag"

	"github.com/zion-off/blanc/internal/config"
)

type Global struct {
	Author       string
	Backend      string
	StoreOptions []string
	LogLevel     string
	Verbose      bool
	Quiet        bool
	Help         bool
	Version      bool
}

func (g *Global) Bind(fs *pflag.FlagSet) {
	fs.StringVar(&g.Author, "author", "", "record changes as `NAME` (default user)")
	fs.StringVar(&g.Backend, "backend", "", "use data store `NAME` (default sqlite)")
	fs.StringArrayVar(&g.StoreOptions, "store-opt", nil, "pass backend option `KEY=VALUE` (repeatable)")
	fs.StringVar(&g.LogLevel, "log-level", "", "log `LEVEL`: debug, info, warn or error")
	fs.BoolVarP(&g.Verbose, "verbose", "v", false, "mirror debug logs to stderr")
	fs.BoolVarP(&g.Quiet, "quiet", "q", false, "do not print confirmations")
	fs.BoolVarP(&g.Help, "help", "h", false, "show help")
	fs.BoolVar(&g.Version, "version", false, "print the version")
}

func (g Global) Merge(other Global) Global {
	merged := g
	if other.Author != "" {
		merged.Author = other.Author
	}
	if other.Backend != "" {
		merged.Backend = other.Backend
	}
	if other.LogLevel != "" {
		merged.LogLevel = other.LogLevel
	}
	merged.StoreOptions = append(append([]string(nil), g.StoreOptions...), other.StoreOptions...)
	merged.Verbose = g.Verbose || other.Verbose
	merged.Quiet = g.Quiet || other.Quiet
	merged.Help = g.Help || other.Help
	merged.Version = g.Version || other.Version
	return merged
}

func (g Global) Overrides() config.Overrides {
	level := g.LogLevel
	if level == "" && g.Verbose {
		level = "debug"
	}
	return config.Overrides{Author: g.Author, Backend: g.Backend, StoreOptions: g.StoreOptions, LogLevel: level}
}
