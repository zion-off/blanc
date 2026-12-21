package config

import (
	"path/filepath"
	"strings"

	"github.com/zion-off/blanc/internal/store"
)

var secretMarkers = []string{"password", "secret", "token", "key"}

// SecretOption reports whether a store option may hold a secret, judged by
// its name. Such an option is masked when shown and never written to disk.
func SecretOption(name string) bool {
	lower := strings.ToLower(name)
	for _, marker := range secretMarkers {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

// StoreOptionValue returns the value a store option means wherever it is
// used: a relative path is made absolute, relative to the directory blanc
// runs in.
func StoreOptionValue(key, value string) string {
	if key != store.OptionPath || value == "" {
		return value
	}
	if abs, err := filepath.Abs(value); err == nil {
		return abs
	}
	return value
}
