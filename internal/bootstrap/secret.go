package bootstrap

import "strings"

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
