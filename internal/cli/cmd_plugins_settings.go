package cli

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/pflag"

	"github.com/zion-off/blanc/internal/config"
	"github.com/zion-off/blanc/internal/plugins"
)

type pluginSetting struct {
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	Changed bool   `json:"changed"`
	File    string `json:"file"`
}

type pluginSwitch struct {
	name    string
	enabled bool
	apply   func(ConfigEditor, Global, []string) (config.PluginEdit, error)
	done    string
	already string
}

var (
	enableSwitch = pluginSwitch{
		name: "enable", enabled: true, done: "enabled %s in %s", already: "%s is already enabled",
		apply: func(e ConfigEditor, g Global, names []string) (config.PluginEdit, error) {
			return e.EnablePlugins(g, names)
		},
	}
	disableSwitch = pluginSwitch{
		name: "disable", enabled: false, done: "disabled %s in %s", already: "%s is not enabled",
		apply: func(e ConfigEditor, g Global, names []string) (config.PluginEdit, error) {
			return e.DisablePlugins(g, names)
		},
	}
)

func (s pluginSwitch) line(name string, changed bool, file string) string {
	if changed {
		return fmt.Sprintf(s.done, name, file)
	}
	return fmt.Sprintf(s.already, name)
}

type pluginsEnable struct{ jsonFlag }

func (c *pluginsEnable) Spec() Spec {
	return Spec{
		Name:    "plugins enable",
		Args:    "NAME...",
		Summary: "add plugins to the plugins setting of the user configuration file",
		Notes:   "blanc runs the programs 'blanc-plugin-NAME' from PATH for the plugins listed there. Only the plugins line of the file changes; a plugin that is already enabled is left alone. Warns when the program is not on PATH.",
		MinArgs: 1,
		MaxArgs: -1,
	}
}

func (c *pluginsEnable) Bind(fs *pflag.FlagSet) { c.bindJSON(fs) }

func (c *pluginsEnable) Run(ctx context.Context, call *Call) error {
	return call.switchPlugins(ctx, c.JSON, enableSwitch)
}

type pluginsDisable struct{ jsonFlag }

func (c *pluginsDisable) Spec() Spec {
	return Spec{
		Name:    "plugins disable",
		Args:    "NAME...",
		Summary: "remove plugins from the plugins setting of the user configuration file",
		Notes:   "blanc stops running the plugins. Their programs stay installed, and a [plugin.NAME] table stays in the file. A plugin that is not enabled is left alone.",
		MinArgs: 1,
		MaxArgs: -1,
	}
}

func (c *pluginsDisable) Bind(fs *pflag.FlagSet) { c.bindJSON(fs) }

func (c *pluginsDisable) Run(ctx context.Context, call *Call) error {
	return call.switchPlugins(ctx, c.JSON, disableSwitch)
}

func (c *Call) switchPlugins(ctx context.Context, asJSON bool, sw pluginSwitch) error {
	names := uniqueNames(c.Args)
	for _, name := range names {
		if err := plugins.ValidateName(name); err != nil {
			return err
		}
	}
	cfg, err := c.LoadConfig()
	if err != nil {
		return err
	}
	writeWarnings(c.Env.Stderr, cfg.Warnings)
	log, closer := c.openLog(cfg)
	defer closer.Close()

	edit, err := sw.apply(c.editor, c.Global, names)
	if err != nil {
		log.ErrorContext(ctx, "plugins setting not changed", "plugins", names, "action", sw.name, "error", err)
		return err
	}
	log.InfoContext(ctx, "plugins setting changed", "plugins", names, "action", sw.name, "changed", edit.Changed, "file", edit.Path)

	report := pluginReport{home: c.displayHome()}
	settings := make([]pluginSetting, len(names))
	lines := make([]string, len(names))
	for i, name := range names {
		changed := slices.Contains(edit.Changed, name)
		settings[i] = pluginSetting{Name: name, Enabled: sw.enabled, Changed: changed, File: edit.Path}
		lines[i] = sw.line(name, changed, report.shown(edit.Path))
	}
	if err := c.Result(asJSON, settings, edit.Changed, strings.Join(lines, "\n")); err != nil {
		return err
	}
	if sw.enabled {
		c.warnMissingPrograms(names)
	}
	return nil
}

func (c *Call) warnMissingPrograms(names []string) {
	for _, name := range names {
		program := plugins.ProgramPrefix + name
		if _, found := lookPath(c.Env.Getenv("PATH"), program); !found {
			fmt.Fprintf(c.Env.Stderr, "blanc: warning: %s is not on your PATH; blanc cannot run %s until it is installed, try 'blanc plugins install %s'\n", program, name, name)
		}
	}
}

func uniqueNames(names []string) []string {
	var unique []string
	for _, name := range names {
		if !slices.Contains(unique, name) {
			unique = append(unique, name)
		}
	}
	return unique
}
