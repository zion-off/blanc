package plugindist

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOrigins(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "plugin-sources.json")
	o := NewOrigins(path)
	if got, err := o.Load(); err != nil || len(got) != 0 {
		t.Fatalf("empty = %v, %v", got, err)
	}
	if err := o.Set("acme", "zion-off/blanc-plugin-acme"); err != nil {
		t.Fatal(err)
	}
	if err := o.Set("other", "a/b"); err != nil {
		t.Fatal(err)
	}
	if err := o.Set("other", ""); err != nil {
		t.Fatal(err)
	}
	if err := o.Set("never-known", ""); err != nil {
		t.Fatal(err)
	}
	got, err := o.Load()
	if err != nil || fmt.Sprint(got) != "map[acme:zion-off/blanc-plugin-acme]" {
		t.Errorf("origins = %v, %v", got, err)
	}
	if entries, _ := os.ReadDir(filepath.Dir(path)); len(entries) != 1 {
		t.Errorf("directory holds %d entries, want 1", len(entries))
	}
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := o.Load(); err == nil || !strings.Contains(err.Error(), "delete the file") {
		t.Errorf("err = %v", err)
	}
}
