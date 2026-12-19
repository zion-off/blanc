package cli

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/zion-off/blanc/internal/plugindist"
)

type pluginAction string

const (
	actionInstalled   pluginAction = "installed"
	actionUpdated     pluginAction = "updated"
	actionReinstalled pluginAction = "reinstalled"
	actionUnchanged   pluginAction = "unchanged"
)

type installRequest struct {
	entry   plugindist.Entry
	release plugindist.Plugin
	force   bool
}

type installPlan struct {
	command  string
	requests []installRequest
}

func (p installPlan) names() []string {
	names := make([]string, len(p.requests))
	for i, r := range p.requests {
		names[i] = r.entry.Name
	}
	return names
}

func parseRefs(args []string) ([]plugindist.Ref, error) {
	refs := make([]plugindist.Ref, len(args))
	for i, arg := range args {
		ref, err := plugindist.ParseRef(arg)
		if err != nil {
			return nil, usagef("%v", err)
		}
		refs[i] = ref
	}
	return refs, nil
}

func installRepos(refs []plugindist.Ref) func(map[string]string) []string {
	return func(map[string]string) []string {
		repos := make([]string, len(refs))
		for i, ref := range refs {
			repos[i] = ref.Repo
		}
		return repos
	}
}

func (c pluginCatalog) requestsFor(refs []plugindist.Ref) ([]installRequest, error) {
	var requests []installRequest
	seen := map[string]plugindist.Ref{}
	for _, ref := range refs {
		request, err := c.requestFor(ref)
		if err != nil {
			return nil, err
		}
		name := request.entry.Name
		if earlier, dup := seen[name]; dup {
			if earlier.Repo != ref.Repo || earlier.Version != ref.Version {
				return nil, usagef("plugin '%s' is named twice with different sources or versions", name)
			}
			continue
		}
		seen[name] = ref
		requests = append(requests, request)
	}
	return requests, nil
}

func (c pluginCatalog) requestFor(ref plugindist.Ref) (installRequest, error) {
	entry, err := c.entryFor(ref)
	if err != nil {
		return installRequest{}, err
	}
	if ref.Version == "" {
		return installRequest{entry: entry, release: entry.Plugin}, nil
	}
	release, ok := entry.Release(ref.Version)
	if !ok {
		return installRequest{}, usagef("plugin '%s' has no release %s; available: %s", entry.Name, ref.Version, strings.Join(entry.Versions(), ", "))
	}
	return installRequest{entry: entry, release: release, force: true}, nil
}

func (c pluginCatalog) entryFor(ref plugindist.Ref) (plugindist.Entry, error) {
	entries := c.byRepo[ref.Repo]
	switch {
	case ref.Name != "":
		return c.entryNamed(entries, ref)
	case ref.Folder != "":
		entries = slices.DeleteFunc(slices.Clone(entries), func(e plugindist.Entry) bool { return e.Dir != ref.Folder })
		if len(entries) == 0 {
			return plugindist.Entry{}, usagef("%s publishes no plugin in the folder '%s'", plugindist.SourceName(ref.Repo), ref.Folder)
		}
	}
	if len(entries) != 1 {
		return plugindist.Entry{}, usagef("%s publishes several plugins (%s); name the folder of one, such as %s/%s", plugindist.SourceName(ref.Repo), describeFolders(entries), plugindist.SourceName(ref.Repo), entries[0].Dir)
	}
	return entries[0], nil
}

func (c pluginCatalog) entryNamed(entries []plugindist.Entry, ref plugindist.Ref) (plugindist.Entry, error) {
	i := slices.IndexFunc(entries, func(e plugindist.Entry) bool { return e.Name == ref.Name })
	if i < 0 {
		return plugindist.Entry{}, usagef("unknown plugin '%s'; run 'blanc plugins' to list the available plugins", ref.Name)
	}
	return entries[i], nil
}

func describeFolders(entries []plugindist.Entry) string {
	parts := make([]string, len(entries))
	for i, e := range entries {
		parts[i] = e.Name + " in " + e.Dir
	}
	return strings.Join(parts, ", ")
}

func (c pluginCatalog) switchSources(requests []installRequest, replace bool) ([]installRequest, error) {
	switched := slices.Clone(requests)
	for i, r := range switched {
		current := c.origins[r.entry.Name]
		if !r.entry.Installed || current == r.entry.Source {
			continue
		}
		if !replace {
			return nil, fmt.Errorf("plugin '%s' is installed from %s; pass --replace to install it from %s instead", r.entry.Name, plugindist.SourceName(current), plugindist.SourceName(r.entry.Source))
		}
		switched[i].force = true
	}
	return switched, nil
}

func (c pluginCatalog) untrusted(requests []installRequest) map[string][]string {
	untrusted := map[string][]string{}
	for _, r := range requests {
		if r.entry.Source != "" && c.origins[r.entry.Name] != r.entry.Source {
			untrusted[r.entry.Source] = append(untrusted[r.entry.Source], r.release.Name+" "+r.release.Version)
		}
	}
	return untrusted
}

func (c pluginCatalog) updateRequests(args []string) ([]installRequest, error) {
	if len(args) == 0 {
		return c.installedRequests(), nil
	}
	var requests []installRequest
	for _, name := range uniqueNames(args) {
		if strings.ContainsAny(name, "@/") {
			return nil, usagef("'%s': update takes plugin names only; run 'blanc plugins install NAME@VERSION' or 'blanc plugins install OWNER/REPO' to choose a version or a source", name)
		}
		request, err := c.updateRequestFor(name)
		if err != nil {
			return nil, err
		}
		requests = append(requests, request)
	}
	return requests, nil
}

func (c pluginCatalog) installedRequests() []installRequest {
	var requests []installRequest
	for _, repo := range c.repos() {
		for _, e := range c.byRepo[repo] {
			if e.Installed && c.origins[e.Name] == repo {
				requests = append(requests, installRequest{entry: e, release: e.Plugin, force: true})
			}
		}
	}
	return requests
}

func (c pluginCatalog) updateRequestFor(name string) (installRequest, error) {
	repo := c.origins[name]
	entry, err := c.entryFor(plugindist.Ref{Repo: repo, Name: name})
	if err != nil {
		return installRequest{}, err
	}
	if !entry.Installed {
		return installRequest{}, fmt.Errorf("plugin '%s' is not installed; run 'blanc plugins install %s'", name, name)
	}
	return installRequest{entry: entry, release: entry.Plugin, force: true}, nil
}

type pluginResult struct {
	Name         string       `json:"name"`
	Version      string       `json:"version"`
	Previous     string       `json:"previous,omitempty"`
	Action       pluginAction `json:"action"`
	Source       string       `json:"source"`
	Enabled      bool         `json:"enabled"`
	NewlyEnabled bool         `json:"newly_enabled"`
	Path         string       `json:"path"`
}

func (r pluginResult) changed() bool { return r.Action != actionUnchanged || r.NewlyEnabled }

type pluginInstaller struct {
	repo PluginRepo
	dir  string
	log  *slog.Logger
}

func (i pluginInstaller) run(ctx context.Context, notify func(format string, args ...any), plan installPlan) ([]pluginResult, error) {
	i.log.InfoContext(ctx, "plugins "+plan.command+" requested", "plugins", plan.names(), "dir", i.dir)
	results := make([]pluginResult, 0, len(plan.requests))
	for _, r := range plan.requests {
		source := plugindist.SourceName(r.entry.Source)
		if !r.force && r.entry.UpToDate() {
			i.log.InfoContext(ctx, "plugin left alone", "plugin", r.entry.Name, "source", source, "installed", r.entry.InstalledVersion, "latest", r.entry.Version, "status", r.entry.Status().String())
			results = append(results, pluginResult{Name: r.entry.Name, Version: r.entry.InstalledVersion, Action: actionUnchanged, Source: source, Path: r.entry.Path})
			continue
		}
		notify("downloading %s %s…", r.release.Name, r.release.Version)
		path, err := i.repo.Install(ctx, r.release, i.dir)
		if err != nil {
			return results, fmt.Errorf("install %s %s: %w", r.release.Name, r.release.Version, err)
		}
		results = append(results, pluginResult{Name: r.release.Name, Version: r.release.Version, Previous: r.entry.InstalledVersion, Action: actionOf(r), Source: source, Path: path})
		if err := i.repo.Remember(r.release.Name, r.entry.Source); err != nil {
			return results, fmt.Errorf("the plugin %s was installed but its source could not be recorded: %w", r.release.Name, err)
		}
	}
	return results, nil
}

func actionOf(r installRequest) pluginAction {
	switch {
	case !r.entry.Installed:
		return actionInstalled
	case r.entry.InstalledVersion == r.release.Version:
		return actionReinstalled
	}
	return actionUpdated
}

type pluginEnabler struct {
	editor ConfigEditor
	global Global
	log    *slog.Logger
}

func (e pluginEnabler) enable(ctx context.Context, results []pluginResult) (string, error) {
	names := make([]string, len(results))
	for i, r := range results {
		names[i] = r.Name
	}
	edit, err := e.editor.EnablePlugins(e.global, names)
	if err != nil {
		e.log.ErrorContext(ctx, "plugins not enabled", "plugins", names, "error", err)
		return "", fmt.Errorf("the plugins were installed but could not be enabled: %w", err)
	}
	for i := range results {
		results[i].Enabled = slices.Contains(edit.Plugins, results[i].Name)
		results[i].NewlyEnabled = slices.Contains(edit.Changed, results[i].Name)
	}
	e.log.InfoContext(ctx, "plugins enabled", "plugins", edit.Changed, "file", edit.Path)
	return edit.Path, nil
}

func recordEnabledState(results []pluginResult, s *pluginSession) {
	for i := range results {
		results[i].Enabled = s.enabled(results[i].Name)
	}
}
