package config

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/plugins"
)

type Plugin = plugins.Spec

var pluginKeys = listed(append([]string{"command"}, plugins.LimitKeys()...))

func listed(words []string) string {
	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
}

func parsePlugins(rawEnabled, rawTables any) ([]Plugin, error) {
	enabled, err := pluginNames(rawEnabled)
	if err != nil {
		return nil, err
	}
	specs, err := pluginTables(rawTables)
	if err != nil {
		return nil, err
	}
	parsed := make([]Plugin, 0, len(enabled))
	seen := make(map[string]bool, len(enabled))
	for _, name := range enabled {
		if err := plugins.ValidateName(name); err != nil {
			return nil, fmt.Errorf("plugins: %w", err)
		}
		if seen[name] {
			return nil, domain.Invalid("plugins: %q is listed more than once", name)
		}
		seen[name] = true
		spec, ok := specs[name]
		if !ok {
			spec = Plugin{Name: name}
		}
		parsed = append(parsed, spec)
	}
	return parsed, nil
}

func pluginNames(raw any) ([]string, error) {
	if raw == nil {
		return nil, nil
	}
	values, ok := raw.([]any)
	if !ok {
		return nil, domain.Invalid("plugins must be a list of plugin names, such as [\"claude\"]")
	}
	names := make([]string, 0, len(values))
	for _, value := range values {
		name, ok := value.(string)
		if !ok {
			return nil, domain.Invalid("plugins must be a list of plugin names, such as [\"claude\"]")
		}
		names = append(names, name)
	}
	return names, nil
}

func pluginTables(raw any) (map[string]Plugin, error) {
	if raw == nil {
		return nil, nil
	}
	tables, ok := raw.(map[string]any)
	if !ok {
		return nil, domain.Invalid("plugin must hold one [plugin.NAME] table per plugin")
	}
	specs := make(map[string]Plugin, len(tables))
	for _, name := range sortedKeys(tables) {
		table, ok := tables[name].(map[string]any)
		if !ok {
			return nil, domain.Invalid("plugin.%s must be a table that may set %s", name, pluginKeys)
		}
		spec, err := parsePluginTable(name, table)
		if err != nil {
			return nil, err
		}
		specs[name] = spec
	}
	return specs, nil
}

func parsePluginTable(name string, raw map[string]any) (Plugin, error) {
	spec := Plugin{Name: name}
	for _, key := range sortedKeys(raw) {
		switch value := raw[key]; key {
		case "command":
			command, ok := value.(string)
			if !ok || strings.TrimSpace(command) == "" {
				return Plugin{}, domain.Invalid("plugin.%s.command must be the name or path of a program", name)
			}
			spec.Command = command
		default:
			if !slices.Contains(plugins.LimitKeys(), key) {
				return Plugin{}, domain.Invalid("plugin.%s.%s: unknown key; a plugin takes only %s, and reads any settings of its own from its own configuration", name, key, pluginKeys)
			}
			d, err := pluginDuration(name, key, value)
			if err != nil {
				return Plugin{}, err
			}
			spec.SetLimit(key, d)
		}
	}
	if err := spec.Validate(); err != nil {
		return Plugin{}, err
	}
	return spec, nil
}

func pluginDuration(name, key string, value any) (time.Duration, error) {
	text, _ := value.(string)
	d, err := time.ParseDuration(text)
	if err != nil {
		return 0, domain.Invalid("plugin.%s.%s %v is not a duration such as 5s or 1m", name, key, value)
	}
	return d, nil
}
