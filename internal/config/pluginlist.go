package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/xdg"
)

var pluginsAssignment = regexp.MustCompile(`^[ \t]*plugins[ \t]*=[ \t]*`)

func UserPath(dirs xdg.Dirs) string {
	return filepath.Join(dirs.ConfigHome(), "blanc", "config.toml")
}

type PluginEdit struct {
	Path    string
	Changed []string
	Plugins []string
}

func EnablePlugins(path string, names []string) (PluginEdit, error) {
	return editPlugins(path, func(current []string) ([]string, []string) {
		next := slices.Clone(current)
		var added []string
		for _, name := range names {
			if !slices.Contains(next, name) {
				next = append(next, name)
				added = append(added, name)
			}
		}
		return next, added
	})
}

func DisablePlugins(path string, names []string) (PluginEdit, error) {
	return editPlugins(path, func(current []string) ([]string, []string) {
		var removed []string
		for _, name := range names {
			if slices.Contains(current, name) && !slices.Contains(removed, name) {
				removed = append(removed, name)
			}
		}
		next := slices.DeleteFunc(slices.Clone(current), func(name string) bool { return slices.Contains(removed, name) })
		return next, removed
	})
}

func editPlugins(path string, change func(current []string) (next, changed []string)) (PluginEdit, error) {
	target, err := configTarget(path)
	if err != nil {
		return PluginEdit{}, err
	}
	unlock, err := lockDirectory(filepath.Dir(target))
	if err != nil {
		return PluginEdit{}, fmt.Errorf("lock the directory of config %s: %w", path, err)
	}
	defer unlock()
	return rewriteConfig(path, target, change)
}

func configTarget(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	switch {
	case err == nil:
		return resolved, nil
	case !errors.Is(err, fs.ErrNotExist):
		return "", fmt.Errorf("resolve config %s: %w", path, err)
	}
	if info, linkErr := os.Lstat(path); linkErr == nil && info.Mode()&fs.ModeSymlink != 0 {
		return "", fmt.Errorf("config %s is a symbolic link to a file that does not exist", path)
	}
	return path, nil
}

func rewriteConfig(path, target string, change func(current []string) (next, changed []string)) (PluginEdit, error) {
	data, err := os.ReadFile(target)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return PluginEdit{}, fmt.Errorf("read config %s: %w", path, err)
	}
	current, present, err := decodePluginList(data)
	if err != nil {
		return PluginEdit{}, fmt.Errorf("config %s: %w", path, err)
	}
	next, changed := change(current)
	result := PluginEdit{Path: path, Changed: changed, Plugins: next}
	if len(changed) == 0 {
		return result, nil
	}
	edited, err := rewritePluginList(string(data), next, present)
	if err != nil {
		return PluginEdit{}, fmt.Errorf("config %s: %w; edit plugins by hand", path, err)
	}
	if err := verifyPluginEdit(data, []byte(edited), next); err != nil {
		return PluginEdit{}, fmt.Errorf("config %s: %w; edit plugins by hand", path, err)
	}
	if err := writeAtomically(target, []byte(edited)); err != nil {
		return PluginEdit{}, fmt.Errorf("write config %s: %w", path, err)
	}
	return result, nil
}

func decodePluginList(data []byte) (names []string, present bool, err error) {
	var raw map[string]any
	if err := toml.Unmarshal(data, &raw); err != nil {
		return nil, false, fmt.Errorf("parse: %w", err)
	}
	value, present := raw["plugins"]
	if !present {
		return nil, false, nil
	}
	items, ok := value.([]any)
	if !ok {
		return nil, true, domain.Invalid("plugins must be a list of plugin names, such as [\"claude\"]")
	}
	for _, item := range items {
		name, ok := item.(string)
		if !ok {
			return nil, true, domain.Invalid("plugins must be a list of plugin names, such as [\"claude\"]")
		}
		names = append(names, name)
	}
	return names, true, nil
}

func renderPluginList(names []string) string {
	quoted := make([]string, len(names))
	for i, name := range names {
		quoted[i] = strconv.Quote(name)
	}
	return "plugins = [" + strings.Join(quoted, ", ") + "]"
}

func rewritePluginList(text string, names []string, present bool) (string, error) {
	eol := "\n"
	if strings.Contains(text, "\r\n") {
		eol = "\r\n"
	}
	lines := splitKeepingEnds(text)
	offsets := make([]int, len(lines)+1)
	for i, line := range lines {
		offsets[i+1] = offsets[i] + len(line)
	}
	header := len(lines)
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimLeft(line, " \t"), "[") {
			header = i
			break
		}
	}
	if present {
		for i := 0; i < header; i++ {
			loc := pluginsAssignment.FindStringIndex(lines[i])
			if loc == nil {
				continue
			}
			start := offsets[i] + loc[1]
			end, err := arrayEnd(text, start)
			if err != nil {
				return "", err
			}
			return text[:offsets[i]] + renderPluginList(names) + text[end:], nil
		}
		return "", errors.New("the plugins setting was not found at the top of the file")
	}
	insertAt := header
	for insertAt > 0 && strings.HasPrefix(strings.TrimLeft(lines[insertAt-1], " \t"), "#") {
		insertAt--
	}
	line := renderPluginList(names) + eol
	at := offsets[insertAt]
	switch {
	case insertAt < len(lines):
		return text[:at] + line + eol + text[at:], nil
	case text == "":
		return line, nil
	case strings.HasSuffix(text, "\n"):
		return text + line, nil
	}
	return text + eol + line, nil
}

func splitKeepingEnds(text string) []string {
	var lines []string
	for text != "" {
		i := strings.IndexByte(text, '\n')
		if i < 0 {
			lines = append(lines, text)
			break
		}
		lines = append(lines, text[:i+1])
		text = text[i+1:]
	}
	return lines
}

func arrayEnd(text string, start int) (int, error) {
	if start >= len(text) || text[start] != '[' {
		return 0, errors.New("plugins is not written as a list on one assignment")
	}
	for i := start + 1; i < len(text); i++ {
		switch c := text[i]; c {
		case '#':
			return 0, errors.New("the plugins list contains a comment")
		case '"', '\'':
			end, err := stringEnd(text, i)
			if err != nil {
				return 0, err
			}
			i = end
		case ']':
			return i + 1, nil
		}
	}
	return 0, errors.New("the plugins list is not closed")
}

func stringEnd(text string, start int) (int, error) {
	quote := text[start]
	for i := start + 1; i < len(text); i++ {
		switch {
		case text[i] == '\\' && quote == '"':
			i++
		case text[i] == quote:
			return i, nil
		case text[i] == '\n':
			return 0, errors.New("a string in the plugins list is not closed")
		}
	}
	return 0, errors.New("a string in the plugins list is not closed")
}

func verifyPluginEdit(before, after []byte, want []string) error {
	var old, edited map[string]any
	if err := toml.Unmarshal(before, &old); err != nil {
		return fmt.Errorf("parse the current file: %w", err)
	}
	if err := toml.Unmarshal(after, &edited); err != nil {
		return fmt.Errorf("the edited file would not parse: %w", err)
	}
	expected := make([]any, len(want))
	for i, name := range want {
		expected[i] = name
	}
	if old == nil {
		old = map[string]any{}
	}
	old["plugins"] = expected
	if !reflect.DeepEqual(old, edited) {
		return errors.New("the edit would change more than the plugins list")
	}
	return nil
}

func writeAtomically(target string, data []byte) error {
	mode := fs.FileMode(0o644)
	if info, err := os.Stat(target); err == nil {
		mode = info.Mode().Perm()
	}
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	staged, err := os.CreateTemp(dir, ".config.toml.")
	if err != nil {
		return err
	}
	defer os.Remove(staged.Name())
	if _, err := bytes.NewReader(data).WriteTo(staged); err != nil {
		staged.Close()
		return err
	}
	if err := staged.Chmod(mode); err != nil {
		staged.Close()
		return err
	}
	if err := staged.Sync(); err != nil {
		staged.Close()
		return err
	}
	if err := staged.Close(); err != nil {
		return err
	}
	return os.Rename(staged.Name(), target)
}
