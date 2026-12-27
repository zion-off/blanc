package uistate

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestFile_KeepsHiddenStatusesSortedAndOnce(t *testing.T) {
	f := NewFile(filepath.Join(t.TempDir(), "state.json"))
	for _, key := range []string{"todo", "done", "todo", "blocked"} {
		if err := f.SetStatusesHidden([]string{key}, true); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.SetStatusesHidden([]string{"done"}, false); err != nil {
		t.Fatal(err)
	}
	got, err := f.HiddenStatuses()
	if err != nil || !slices.Equal(got, []string{"blocked", "todo"}) {
		t.Fatalf("hidden = %v, %v", got, err)
	}
}
