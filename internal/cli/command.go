package cli

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/pflag"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/cli/render"
	"github.com/zion-off/blanc/internal/config"
)

type Spec struct {
	Name    string
	Args    string
	Summary string
	Notes   string
	MinArgs int
	MaxArgs int
}

type Command interface {
	Spec() Spec
	Bind(fs *pflag.FlagSet)
	Run(ctx context.Context, call *Call) error
}

// changesRetention is a Command that changes what the retention sweep
// would do, by changing the settings or a list's archive state or
// switches. Its session opens without the startup sweep.
type changesRetention interface {
	changesRetention()
}

// retentionChange marks a Command as changesRetention.
type retentionChange struct{}

func (retentionChange) changesRetention() {}

func startupSweep(cmd Command) StartupSweep {
	if _, ok := cmd.(changesRetention); ok {
		return NoSweepOnOpen
	}
	return SweepOnOpen
}

type Call struct {
	Args    []string
	Flags   *pflag.FlagSet
	Global  Global
	Env     Env
	session *session
	loader  ConfigLoader
	plugins PluginCatalog
	keys    KeyCatalog
	repos   PluginRepoFactory
	editor  ConfigEditor
	updater UpdaterFactory
}

func (c *Call) Runtime(ctx context.Context) (Runtime, error) { return c.session.Runtime(ctx) }

func (c *Call) Services(ctx context.Context) (*app.Services, error) {
	rt, err := c.Runtime(ctx)
	return rt.Services, err
}

func (c *Call) LoadConfig() (config.Config, error) { return c.loader.Load(c.Global) }

func (c *Call) KeyCatalog() KeyCatalog { return c.keys }

func (c *Call) Plugins(ctx context.Context, cfg config.Config) []PluginStatus {
	return c.plugins.Plugins(ctx, cfg)
}

func (c *Call) Changed(flag string) bool { return c.Flags.Changed(flag) }

func (c *Call) WriteTable(t render.Table) error {
	return t.Write(c.Env.Stdout, c.Env.StdoutTTY)
}

func (c *Call) WriteFields(fields []render.Field) error {
	return render.WriteFields(c.Env.Stdout, fields, c.Env.StdoutTTY)
}

func (c *Call) WriteJSON(v any) error {
	return render.JSON(c.Env.Stdout, v, c.Env.StdoutTTY)
}

func (c *Call) WriteJSONLine(v any) error {
	return render.JSON(c.Env.Stdout, v, false)
}

func (c *Call) Confirm(format string, args ...any) {
	if c.Env.StdoutTTY && !c.Global.Quiet {
		fmt.Fprintf(c.Env.Stdout, format+"\n", args...)
	}
}

func (c *Call) Notice(format string, args ...any) {
	if c.Env.StdoutTTY && !c.Global.Quiet {
		fmt.Fprintf(c.Env.Stderr, format+"\n", args...)
	}
}

func (c *Call) Result(asJSON bool, payload any, refs []string, confirmation string) error {
	switch {
	case asJSON:
		return c.WriteJSON(payload)
	case !c.Env.StdoutTTY:
		return writeLines(c.Env.Stdout, refs)
	}
	c.Confirm("%s", confirmation)
	return nil
}

func writeLines(w io.Writer, lines []string) error {
	for _, line := range lines {
		if _, err := fmt.Fprintln(w, line); err != nil {
			return err
		}
	}
	return nil
}
