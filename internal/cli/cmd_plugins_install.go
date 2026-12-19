package cli

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/pflag"
)

type pluginsInstall struct {
	pluginFlags
	noEnable bool
}

func (c *pluginsInstall) Spec() Spec {
	return Spec{
		Name:    "plugins install",
		Args:    "NAME[@VERSION]...",
		Summary: "install the latest release of each named plugin, or the release given after @",
		Notes:   "NAME and NAME@latest install the latest release unless it is already installed. NAME@VERSION, such as claude@0.1.0 or claude@v0.1.0, always installs exactly that release over what is there, which also downgrades. Each plugin is then enabled, which adds its name to plugins in the user configuration file, unless --no-enable is given.\n\n" + pluginsNotes,
		MinArgs: 1,
		MaxArgs: -1,
	}
}

func (c *pluginsInstall) Bind(fs *pflag.FlagSet) {
	fs.BoolVar(&c.noEnable, "no-enable", false, "do not add the plugins to the plugins setting")
	c.bindPlugin(fs)
}

func (c *pluginsInstall) Run(ctx context.Context, call *Call) error {
	session, err := call.openPluginSession(c.prefix)
	if err != nil {
		return err
	}
	defer session.Close()
	refs, err := parseRefs(call.Args)
	if err != nil {
		return err
	}
	catalog, err := session.catalog(ctx, installRepos(refs))
	if err != nil {
		return err
	}
	requests, err := catalog.requestsFor(refs)
	if err != nil {
		return err
	}
	return call.runPlugins(ctx, session, c.JSON, !c.noEnable, installPlan{command: "install", requests: requests})
}

type pluginsUpdate struct{ pluginFlags }

func (c *pluginsUpdate) Spec() Spec {
	return Spec{
		Name:    "plugins update",
		Args:    "[NAME]...",
		Summary: "reinstall installed plugins from their latest release",
		Notes:   "Without NAME every installed plugin is updated. A plugin is always replaced by its latest release, even when it is already at that version or is a newer or local build. A plugin that is not installed is left alone; use 'blanc plugins install'. It does not enable or disable anything.\n\n" + pluginsNotes,
		MaxArgs: -1,
	}
}

func (c *pluginsUpdate) Bind(fs *pflag.FlagSet) { c.bindPlugin(fs) }

func (c *pluginsUpdate) Run(ctx context.Context, call *Call) error {
	session, err := call.openPluginSession(c.prefix)
	if err != nil {
		return err
	}
	defer session.Close()
	catalog, err := session.catalog(ctx, knownRepos)
	if err != nil {
		return err
	}
	requests, err := catalog.updateRequests(call.Args)
	if err != nil {
		return err
	}
	if len(requests) == 0 {
		return call.Result(c.JSON, []pluginResult{}, nil, "no plugins are installed; run 'blanc plugins' to see which are available")
	}
	return call.runPlugins(ctx, session, c.JSON, false, installPlan{command: "update", requests: requests})
}

func (c *Call) runPlugins(ctx context.Context, session *pluginSession, asJSON, enable bool, plan installPlan) error {
	installer := pluginInstaller{repo: session.repo, dir: session.dir, log: session.log}
	results, runErr := installer.run(ctx, c.Notice, plan)
	configFile, enableErr := "", error(nil)
	switch {
	case len(results) == 0:
	case enable:
		enabler := pluginEnabler{editor: c.editor, global: c.Global, log: session.log}
		configFile, enableErr = enabler.enable(ctx, results)
	default:
		recordEnabledState(results, session)
	}
	if len(results) > 0 {
		report := pluginReport{home: session.home}
		if err := c.Result(asJSON, results, changedNames(results), report.confirmation(results, configFile)); err != nil {
			return err
		}
		for _, warning := range pathWarnings(c.Env.Getenv("PATH"), session.dir, results) {
			fmt.Fprintf(c.Env.Stderr, "blanc: warning: %s\n", warning)
		}
	}
	return surfaceBoth(c.Env.Stderr, runErr, enableErr)
}

func surfaceBoth(stderr io.Writer, runErr, enableErr error) error {
	if runErr == nil {
		return enableErr
	}
	if enableErr != nil {
		fmt.Fprintf(stderr, "blanc: %s\n", message(enableErr))
	}
	return runErr
}
