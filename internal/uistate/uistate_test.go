package uistate_test

import (
	"os"
	"path/filepath"
	"slices"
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

func TestAutoHideOff_IsEmptyWithoutAFile(t *testing.T) {
	f, _ := newFile(t)
	if got, err := f.AutoHideOff(); err != nil || len(got) != 0 {
		t.Fatalf("off = %v, err = %v; want none and no error", got, err)
	}
}

func TestSetAutoHide_RemembersOnlyTheListsSwitchedOff(t *testing.T) {
	f, path := newFile(t)
	for _, step := range []struct {
		id int64
		on bool
	}{{7, false}, {3, false}, {7, false}, {9, true}, {3, true}, {12, false}} {
		if err := f.SetAutoHide(step.id, step.on); err != nil {
			t.Fatal(err)
		}
	}
	got, err := uistate.NewFile(path).AutoHideOff()
	if err != nil || !slices.Equal(got, []int64{7, 12}) {
		t.Fatalf("off = %v, err = %v; want [7 12]", got, err)
	}
}

func TestSetAutoHide_KeepsTheInspectorWidthAndTheOtherWay(t *testing.T) {
	f, _ := newFile(t)
	if err := f.SetInspectorWidth(64); err != nil {
		t.Fatal(err)
	}
	if err := f.SetAutoHide(5, false); err != nil {
		t.Fatal(err)
	}
	if err := f.SetInspectorWidth(70); err != nil {
		t.Fatal(err)
	}
	width, err := f.InspectorWidth()
	if err != nil || width != 70 {
		t.Fatalf("width = %d, err = %v; want 70", width, err)
	}
	if off, err := f.AutoHideOff(); err != nil || !slices.Equal(off, []int64{5}) {
		t.Fatalf("off = %v, err = %v; want [5]", off, err)
	}
}

func TestAutoHideOff_AHandWrittenListIsReadInOrderWithoutRepeats(t *testing.T) {
	f, path := newFile(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"auto_hide_off":[9,2,9]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if off, err := f.AutoHideOff(); err != nil || !slices.Equal(off, []int64{2, 9}) {
		t.Fatalf("off = %v, err = %v; want [2 9]", off, err)
	}
	if err := f.SetAutoHide(9, true); err != nil {
		t.Fatal(err)
	}
	if off, err := f.AutoHideOff(); err != nil || !slices.Equal(off, []int64{2}) {
		t.Fatalf("off = %v, err = %v; want [2]", off, err)
	}
}
