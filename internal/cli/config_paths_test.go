package cli_test

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigShowPrintsHomePathsExpanded(t *testing.T) {
	h := newHarness(t)
	h.userConfig("log_file = \"~/logs/blanc.log\"\n")
	out := h.must("config", "show", "--store-opt", "path=~/notes/blanc.db")
	for _, want := range []string{
		"store_path\t" + filepath.Join(h.home, "notes", "blanc.db") + "\n",
		"log_file\t" + filepath.Join(h.home, "logs", "blanc.log") + "\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("config show lacks %q:\n%s", want, out)
		}
	}
}

func TestConfigShowPrintsARelativeStorePathAsGiven(t *testing.T) {
	h := newHarness(t)
	out := h.must("config", "show", "--store-opt", "path=sub/rel.db")
	if want := "store_path\tsub/rel.db\n"; !strings.Contains(out, want) {
		t.Errorf("config show lacks %q:\n%s", want, out)
	}
}
