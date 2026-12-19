package cli

import (
	"fmt"
	"path/filepath"
	"strings"
)

func (r pluginReport) confirmation(results []pluginResult, configFile string) string {
	lines := make([]string, 0, len(results)*2)
	for _, res := range results {
		where := r.shown(res.Path)
		switch {
		case res.Action == actionInstalled:
			lines = append(lines, fmt.Sprintf("installed %s %s (%s)", res.Name, res.Version, where))
		case res.Action == actionUpdated && res.Previous != "":
			lines = append(lines, fmt.Sprintf("updated %s %s -> %s (%s)", res.Name, res.Previous, res.Version, where))
		case res.Action == actionUpdated:
			lines = append(lines, fmt.Sprintf("updated %s to %s (%s)", res.Name, res.Version, where))
		case res.Action == actionReinstalled:
			lines = append(lines, fmt.Sprintf("reinstalled %s %s (%s)", res.Name, res.Version, where))
		default:
			lines = append(lines, fmt.Sprintf("%s %s is already installed (%s)", res.Name, res.Version, where))
		}
		if res.NewlyEnabled {
			lines = append(lines, fmt.Sprintf("enabled %s in %s", res.Name, r.shown(configFile)))
		}
	}
	return strings.Join(lines, "\n")
}

func changedNames(results []pluginResult) []string {
	var names []string
	for _, res := range results {
		if res.changed() {
			names = append(names, res.Name)
		}
	}
	return names
}

func pathWarnings(path, installDir string, results []pluginResult) []string {
	var warnings []string
	for _, res := range results {
		if res.Action == actionUnchanged {
			continue
		}
		program := filepath.Base(res.Path)
		dir, found := lookPath(path, program)
		switch {
		case !found:
			warnings = append(warnings, fmt.Sprintf("%s is not on your PATH; blanc cannot run %s until it is", installDir, program))
		case filepath.Clean(dir) != filepath.Clean(installDir):
			warnings = append(warnings, fmt.Sprintf("another %s at %s comes first on your PATH; blanc runs that one", program, filepath.Join(dir, program)))
		}
	}
	return warnings
}
