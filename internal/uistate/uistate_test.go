package uistate_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zion-off/blanc/internal/uistate"
)

func newFile(t *testing.T) (*uistate.File, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state", "tui.json")
	return uistate.NewFile(path), path
}

func TestInspectorWidth_IsZeroWithoutAFile(t *testing.T) {
	f, _ := newFile(t)
	if got, err := f.InspectorWidth(); err != nil || got != 0 {
		t.Fatalf("width = %d, err = %v; want 0 and no error", got, err)
	}
}

func TestInspectorWidth_IsReadBackByANewFile(t *testing.T) {
	f, path := newFile(t)
	if err := f.SetInspectorWidth(64); err != nil {
		t.Fatal(err)
	}
	got, err := uistate.NewFile(path).InspectorWidth()
	if err != nil || got != 64 {
		t.Fatalf("width = %d, err = %v; want 64", got, err)
	}
}

func TestSetInspectorWidth_CreatesThePrivateDirectoryAndLeavesNoStagingFile(t *testing.T) {
	f, path := newFile(t)
	if err := f.SetInspectorWidth(50); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(path)
	if info, err := os.Stat(dir); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("directory = %v, %v; want mode 0700", info, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("directory holds %v (%v), want only the state file", entries, err)
	}
}

func TestInspectorWidth_ADamagedFileIsAnErrorThatTheNextSaveReplaces(t *testing.T) {
	f, path := newFile(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.InspectorWidth(); err == nil {
		t.Fatal("a damaged file was read without an error")
	}
	if err := f.SetInspectorWidth(70); err != nil {
		t.Fatalf("saving over a damaged file: %v", err)
	}
	if got, err := f.InspectorWidth(); err != nil || got != 70 {
		t.Fatalf("width = %d, err = %v; want 70", got, err)
	}
}

func TestInspectorWidth_ANegativeWidthCountsAsUnset(t *testing.T) {
	f, _ := newFile(t)
	if err := f.SetInspectorWidth(-5); err != nil {
		t.Fatal(err)
	}
	if got, err := f.InspectorWidth(); err != nil || got != 0 {
		t.Fatalf("width = %d, err = %v; want 0", got, err)
	}
}
