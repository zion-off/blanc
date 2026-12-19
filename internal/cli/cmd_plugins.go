package cli

import (
	"context"
	"fmt"

	"github.com/spf13/pflag"

	"github.com/zion-off/blanc/internal/cli/render"
	"github.com/zion-off/blanc/internal/plugindist"
)

const pluginsNotes = "Plugins are read from the releases of the blanc repository on GitHub and installed as 'blanc-plugin-NAME' in PREFIX/bin, where PREFIX is --prefix, else $BLANC_PREFIX, else ~/.local. Every download is checked against the checksums published with its release. Enabling a plugin adds its name to plugins in the user configuration file."

type pluginFlags struct {
	jsonFlag
	prefix string
}

func (f *pluginFlags) bindPlugin(fs *pflag.FlagSet) {
	fs.StringVar(&f.prefix, "prefix", "", "keep plugin programs in `DIR`/bin (default ~/.local)")
	f.bindJSON(fs)
}

type availablePluginView struct {
	Name      string `json:"name"`
	Installed string `json:"installed"`
	Latest    string `json:"latest"`
	Enabled   bool   `json:"enabled"`
	Status    string `json:"status"`
	Source    string `json:"source"`
	Path      string `json:"path"`
}

func newAvailablePluginView(e plugindist.Entry, enabled bool) availablePluginView {
	view := availablePluginView{Name: e.Name, Latest: e.Version, Enabled: enabled, Status: e.Status().String(), Source: plugindist.SourceName(e.Source)}
	if e.Installed {
		view.Installed, view.Path = e.InstalledVersion, e.Path
		if view.Installed == "" {
			view.Installed = "unknown"
		}
	}
	return view
}

type pluginsLs struct{ pluginFlags }

func (c *pluginsLs) Spec() Spec {
	return Spec{
		Name:    "plugins",
		Summary: "list the plugins in the blanc repository with their installed versions",
		Notes:   "Run 'blanc plugins install NAME[@VERSION]...' to install plugins and 'blanc plugins update [NAME]...' to update installed ones. INSTALLED is empty for a plugin that is not installed, and 'unknown' for one whose version cannot be read; ENABLED says whether the user configuration file lists it in plugins.\n\n" + pluginsNotes,
		MaxArgs: 0,
	}
}

func (c *pluginsLs) Bind(fs *pflag.FlagSet) { c.bindPlugin(fs) }

func (c *pluginsLs) Run(ctx context.Context, call *Call) error {
	session, err := call.openPluginSession(c.prefix)
	if err != nil {
		return err
	}
	defer session.Close()
	catalog, err := session.catalog(ctx, knownRepos)
	if err != nil {
		return err
	}
	views := make([]availablePluginView, 0)
	for _, repo := range catalog.repos() {
		for _, e := range catalog.byRepo[repo] {
			if repo == "" || catalog.origins[e.Name] == repo {
				views = append(views, newAvailablePluginView(e, session.enabled(e.Name)))
			}
		}
	}
	if c.JSON {
		return call.WriteJSON(views)
	}
	table := render.Table{Headers: []string{"name", "installed", "latest", "enabled", "status", "source"}}
	for _, v := range views {
		table.Rows = append(table.Rows, []string{v.Name, v.Installed, v.Latest, fmt.Sprint(v.Enabled), v.Status, v.Source})
	}
	return call.WriteTable(table)
}
