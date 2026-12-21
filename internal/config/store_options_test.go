package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zion-off/blanc/internal/config"
)

func TestSecretOptionIsJudgedByName(t *testing.T) {
	for name, want := range map[string]bool{"token": true, "API_KEY": true, "db_password": true, "client_secret": true, "url": false, "path": false} {
		if got := config.SecretOption(name); got != want {
			t.Errorf("SecretOption(%q) = %t, want %t", name, got, want)
		}
	}
}

func TestStoreOptionValueMakesOnlyARelativePathAbsolute(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ key, value, want string }{
		{"path", "data/blanc.db", filepath.Join(cwd, "data", "blanc.db")},
		{"path", filepath.Join(cwd, "blanc.db"), filepath.Join(cwd, "blanc.db")},
		{"path", "", ""},
		{"url", "data/blanc.db", "data/blanc.db"},
	} {
		if got := config.StoreOptionValue(tc.key, tc.value); got != tc.want {
			t.Errorf("StoreOptionValue(%q, %q) = %q, want %q", tc.key, tc.value, got, tc.want)
		}
	}
}
