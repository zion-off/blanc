package config

import (
	"strings"

	"github.com/zion-off/blanc/internal/domain"
)

const DefaultView = "default"

type View struct {
	All       bool
	Lists     []string
	Maximized string
}

type fileView struct {
	Lists     any    `toml:"lists"`
	Maximized string `toml:"maximized"`
}

func parseViews(raw map[string]fileView) (map[string]View, error) {
	views := make(map[string]View, len(raw))
	for _, name := range sortedKeys(raw) {
		if strings.TrimSpace(name) == "" {
			return nil, domain.Invalid("view names must not be empty")
		}
		view, err := raw[name].toView()
		if err != nil {
			return nil, domain.Invalid("view.%s: %v", name, err)
		}
		views[name] = view
	}
	return views, nil
}

func (f fileView) toView() (View, error) {
	view := View{Maximized: strings.TrimSpace(f.Maximized)}
	switch v := f.Lists.(type) {
	case nil:
		return View{}, domain.Invalid("lists is required: use \"all\" or a list of names")
	case string:
		if v != "all" {
			return View{}, domain.Invalid("lists %q must be \"all\" or a list of names", v)
		}
		view.All = true
	case []any:
		for _, item := range v {
			name, ok := item.(string)
			if !ok || strings.TrimSpace(name) == "" {
				return View{}, domain.Invalid("lists must contain non-empty names")
			}
			view.Lists = append(view.Lists, strings.TrimSpace(name))
		}
		if len(view.Lists) == 0 {
			return View{}, domain.Invalid("lists must name at least one list or be \"all\"")
		}
	default:
		return View{}, domain.Invalid("lists must be \"all\" or a list of names")
	}
	return view, nil
}

func mergeViews(base, top map[string]View) map[string]View {
	merged := make(map[string]View, len(base)+len(top))
	for name, v := range base {
		merged[name] = v
	}
	for name, v := range top {
		merged[name] = v
	}
	return merged
}
