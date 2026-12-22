package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/pflag"

	"github.com/zion-off/blanc/internal/config"
	"github.com/zion-off/blanc/internal/plugindist"
	"github.com/zion-off/blanc/internal/selfupdate"
)

const rootNotes = `  LIST is a list id or a list name.
  On a terminal output is aligned in columns; when piped it is tab-separated
  without headers. Add --json to any command that prints data for structure.
  Bare 'blanc' opens the interactive view (mouse and Vim keys; press ? inside).
  It opens [view.default] from the config file if there is one, else all lists;
  a view with lists = "all" follows new lists, an explicit set of lists does not.
  Its terminal title is "blanc — VIEW". Run 'blanc keys' for every key.
  Settings: ~/.config/blanc/config.toml, then .blanc/config.toml found by walking
  up from the current directory (a project file cannot define hooks, plugins or
  backends).
  Exit status: 0 success, 1 failure, 2 usage error, 3 refused by a plugin,
  130 cancelled.`

const rootExamples = `  blanc list add Work
  blanc item add Work "Write the report" --status in-progress
  printf 'one\ntwo\n' | blanc item add Work -
  blanc item ls Work --status todo --json | jq '.[].title'
  blanc item mv 12 --top
  blanc item mv 12 --list Home
  blanc item ls Work --search report
  blanc watch Work
  blanc retention set --archive-after 14
  blanc plugins
  blanc plugins install claude
  blanc plugins install claude@v0.1.0
  blanc plugins install zion-off/blanc-plugin-acme
  blanc plugins update
  blanc plugins disable claude
  blanc update
  blanc --lists Work,Home --max Work
  blanc --view work`

func environmentLines() [][2]string {
	return [][2]string{
		{config.EnvBackend, "backend name (default sqlite); unknown names run 'blanc-store-<name>' from PATH"},
		{config.EnvStorePrefix + "<KEY>", "option passed to the backend, e.g. " + config.EnvStorePrefix + "PATH=/tmp/blanc.db"},
		{config.EnvLogLevel, "debug, info, warn or error (default info)"},
		{config.EnvLogFile, "log file (default ~/.local/state/blanc/blanc.log)"},
		{config.EnvTheme, "interactive view theme: auto, light or dark (default auto)"},
		{config.EnvCorners, "corners of chips, buttons and dialogs: rounded or square (default square)"},
		{envPrefix, "where 'blanc plugins' installs programs: PREFIX/bin (default ~/.local)"},
		{selfupdate.EnvInstallURL, "where 'blanc update' fetches install.sh from (default " + selfupdate.DefaultInstallURL + ")"},
		{plugindist.EnvAPIURL, "GitHub API address that 'blanc plugins' reads releases from (default https://api.github.com)"},
		{plugindist.EnvToken, "sent to the GitHub API by 'blanc plugins' to raise its rate limit and to read private repositories (default: the token of the gh cli)"},
		{"NO_COLOR", "disable color"},
		{"PATH", "where 'blanc-store-<name>' backends and 'blanc-plugin-<name>' plugins are looked up"},
		{"XDG_CONFIG_HOME", "config in $XDG_CONFIG_HOME/blanc/config.toml (default ~/.config)"},
		{"XDG_DATA_HOME", "sqlite data in $XDG_DATA_HOME/blanc/blanc.db (default ~/.local/share)"},
	}
}

func writeRootHelp(w io.Writer, reg *Registry) {
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  blanc [OPTION]...             open the interactive view")
	fmt.Fprintln(w, "  blanc COMMAND [OPTION]... [ARGUMENT]...")
	fmt.Fprintln(w, "  blanc help [COMMAND]")
	fmt.Fprintln(w, "\nCommands:")
	writeCommandTable(w, reg.all())
	fmt.Fprintln(w, "\nOptions for the interactive view (only without a command):")
	fmt.Fprint(w, launchFlagUsages())
	fmt.Fprintln(w, "\nOptions for every command:")
	fmt.Fprint(w, globalUsages())
	fmt.Fprintln(w, "\nNotes:")
	fmt.Fprintln(w, rootNotes)
	fmt.Fprintln(w, "\nEnvironment:")
	writeEnvironment(w)
	fmt.Fprintln(w, "\nExamples:")
	fmt.Fprintln(w, rootExamples)
}

func writeEnvironment(w io.Writer) {
	lines := environmentLines()
	width := 0
	for _, l := range lines {
		width = max(width, len(l[0]))
	}
	for _, l := range lines {
		fmt.Fprintf(w, "  %-*s  %s\n", width, l[0], l[1])
	}
}

func writeCommandTable(w io.Writer, commands []*bound) {
	width := 0
	for _, b := range commands {
		width = max(width, len(b.synopsis()))
	}
	for _, b := range commands {
		fmt.Fprintf(w, "  %-*s  %s\n", width, b.synopsis(), b.spec.Summary)
		if flags := b.flagSynopsis(); flags != "" {
			fmt.Fprintf(w, "      %s\n", flags)
		}
	}
}

func writeGroupHelp(w io.Writer, group string, members []*bound) {
	fmt.Fprintf(w, "Usage:\n  blanc %s COMMAND [OPTION]... [ARGUMENT]...\n\nCommands:\n", group)
	writeCommandTable(w, members)
	fmt.Fprintf(w, "\nTry 'blanc %s COMMAND --help' for the options of one command.\n", group)
}

func writeCommandHelp(w io.Writer, b *bound, subcommands []*bound) {
	fmt.Fprintf(w, "Usage:\n  blanc %s [OPTION]...\n\n%s\n", b.synopsis(), b.spec.Summary)
	if b.spec.Notes != "" {
		fmt.Fprintf(w, "\n%s\n", b.spec.Notes)
	}
	if len(subcommands) > 0 {
		fmt.Fprintln(w, "\nCommands:")
		writeCommandTable(w, subcommands)
		fmt.Fprintf(w, "\nTry 'blanc %s COMMAND --help' for the options of one command.\n", b.spec.Name)
	}
	if usages := formatFlags(b.local); usages != "" {
		fmt.Fprintf(w, "\nOptions:\n%s", usages)
	}
	fmt.Fprintln(w, "\nRun 'blanc --help' for the options that every command takes.")
}

func globalUsages() string {
	var g Global
	fs := pflag.NewFlagSet("global", pflag.ContinueOnError)
	fs.SortFlags = false
	g.Bind(fs)
	return formatFlags(fs)
}

func formatFlags(fs *pflag.FlagSet) string {
	type row struct{ left, usage string }
	var rows []row
	width := 0
	fs.VisitAll(func(f *pflag.Flag) {
		name, usage := pflag.UnquoteUsage(f)
		left := "      --" + f.Name
		if f.Shorthand != "" {
			left = "  -" + f.Shorthand + ", --" + f.Name
		}
		if f.Value.Type() != "bool" {
			left += " " + name
		}
		rows = append(rows, row{left, usage})
		width = max(width, len(left))
	})
	var sb strings.Builder
	for _, r := range rows {
		fmt.Fprintf(&sb, "%-*s  %s\n", width, r.left, r.usage)
	}
	return sb.String()
}
