package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/pflag"

	"github.com/zion-off/blanc/internal/config"
)

type ViewSpec struct {
	Name      string
	All       bool
	Lists     []string
	Maximized string
}

type launchFlags struct {
	lists []string
	max   string
	view  string

	listsSet, maxSet, viewSet bool
}

func (l *launchFlags) Bind(fs *pflag.FlagSet) {
	fs.StringSliceVarP(&l.lists, "lists", "l", nil, "show only the lists `NAMES` (ids or names, comma separated)")
	fs.StringVar(&l.max, "max", "", "start with `LIST` maximized")
	fs.StringVar(&l.view, "view", "", "open the view `NAME` from the config file")
}

func (l *launchFlags) capture(fs *pflag.FlagSet) {
	l.listsSet, l.maxSet, l.viewSet = fs.Changed("lists"), fs.Changed("max"), fs.Changed("view")
}

func (l launchFlags) used() []string {
	var used []string
	for _, f := range []struct {
		name string
		set  bool
	}{{"--lists", l.listsSet}, {"--max", l.maxSet}, {"--view", l.viewSet}} {
		if f.set {
			used = append(used, f.name)
		}
	}
	return used
}

func launchFlagUsages() string {
	var l launchFlags
	fs := pflag.NewFlagSet("launch", pflag.ContinueOnError)
	fs.SortFlags = false
	l.Bind(fs)
	return formatFlags(fs)
}

func misusedLaunchFlag(err error) string {
	text := err.Error()
	for _, name := range []string{"lists", "max", "view"} {
		if strings.Contains(text, "unknown flag: --"+name) {
			return "--" + name
		}
	}
	if strings.Contains(text, "unknown shorthand flag: 'l'") {
		return "-l"
	}
	return ""
}

func resolveView(flags launchFlags, views map[string]config.View) (ViewSpec, error) {
	spec, err := baseView(flags, views)
	if err != nil {
		return ViewSpec{}, err
	}
	if flags.maxSet {
		max := strings.TrimSpace(flags.max)
		if max == "" {
			return ViewSpec{}, usagef("--max needs a list name or id")
		}
		spec.Maximized = max
	}
	return spec, nil
}

func baseView(flags launchFlags, views map[string]config.View) (ViewSpec, error) {
	switch {
	case flags.listsSet && flags.viewSet:
		return ViewSpec{}, usagef("choose either --lists or --view, not both")
	case flags.listsSet:
		names, err := cleanNames(flags.lists)
		if err != nil {
			return ViewSpec{}, err
		}
		return ViewSpec{Lists: names}, nil
	case flags.viewSet:
		return namedView(flags.view, views)
	}
	if _, ok := views[config.DefaultView]; ok {
		return namedView(config.DefaultView, views)
	}
	return ViewSpec{All: true}, nil
}

func namedView(name string, views map[string]config.View) (ViewSpec, error) {
	view, ok := views[name]
	if !ok {
		return ViewSpec{}, usagef("unknown view '%s'; %s", name, knownViews(views))
	}
	return ViewSpec{Name: name, All: view.All, Lists: append([]string(nil), view.Lists...), Maximized: view.Maximized}, nil
}

func knownViews(views map[string]config.View) string {
	if len(views) == 0 {
		return "no views are defined; add a [view.NAME] table to the config file"
	}
	names := make([]string, 0, len(views))
	for name := range views {
		names = append(names, name)
	}
	sort.Strings(names)
	return fmt.Sprintf("known views: %s", strings.Join(names, ", "))
}

func cleanNames(raw []string) ([]string, error) {
	seen := map[string]bool{}
	names := make([]string, 0, len(raw))
	for _, name := range raw {
		name = strings.TrimSpace(name)
		if name == "" {
			return nil, usagef("--lists must not contain an empty name")
		}
		if !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	return names, nil
}
