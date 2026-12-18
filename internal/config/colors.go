package config

import (
	"sort"
	"strings"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/theme"
)

const (
	CornersSquare  = "square"
	CornersRounded = "rounded"

	DefaultCorners = CornersRounded
	EnvCorners     = "BLANC_CORNERS"
)

var colorVariants = []string{"dark", "light"}

func parseCorners(name string) (string, error) {
	switch name {
	case CornersSquare, CornersRounded:
		return name, nil
	}
	return "", domain.Invalid("corners %q must be one of square, rounded", name)
}

func parseColors(raw map[string]map[string]string) (map[string]map[string]string, error) {
	colors := make(map[string]map[string]string, len(raw))
	for _, variant := range sortedKeys(raw) {
		if !isColorVariant(variant) {
			return nil, domain.Invalid("colors.%s: unknown variant; use %s", variant, strings.Join(colorVariants, " or "))
		}
		colors[variant] = make(map[string]string, len(raw[variant]))
		for _, token := range sortedKeys(raw[variant]) {
			if !theme.IsToken(token) {
				return nil, domain.Invalid("colors.%s.%s: unknown token; known tokens: %s", variant, token, strings.Join(theme.Tokens(), ", "))
			}
			parsed, err := theme.ParseHex(raw[variant][token])
			if err != nil {
				return nil, domain.Invalid("colors.%s.%s: %v", variant, token, err)
			}
			colors[variant][token] = parsed.String()
		}
	}
	return colors, nil
}

func isColorVariant(name string) bool {
	for _, v := range colorVariants {
		if v == name {
			return true
		}
	}
	return false
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func mergeColors(base, top map[string]map[string]string) map[string]map[string]string {
	merged := map[string]map[string]string{}
	for _, layer := range []map[string]map[string]string{base, top} {
		for variant, tokens := range layer {
			if merged[variant] == nil {
				merged[variant] = map[string]string{}
			}
			for token, value := range tokens {
				merged[variant][token] = value
			}
		}
	}
	return merged
}
