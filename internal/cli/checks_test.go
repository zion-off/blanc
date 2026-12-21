package cli_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/cli"
	"github.com/zion-off/blanc/internal/testsupport"
)

func withCheckingPlugins(t *testing.T) *harness {
	t.Helper()
	testsupport.RequirePOSIX(t)
	h := newHarness(t)
	config := "plugins = [\"ci\", \"claude\"]\n"
	for _, name := range []string{"ci", "claude"} {
		config += h.installPlugin(name, testsupport.CheckingPlugin) + "check_timeout = \"300ms\"\n"
	}
	h.userConfig(config)
	h.must("list", "add", "Work")
	for _, title := range []string{"one", "two", "three"} {
		h.must("item", "add", "Work", title)
	}
	return h
}

func (h *harness) titles() string {
	h.t.Helper()
	return h.must("item", "ls", "Work")
}

func TestChecks_TheOutcomeOfACheckDecidesTheOutputAndTheExitStatus(t *testing.T) {
	reports := []string{"ci: Looking up session abc", "claude: Looking up session abc"}
	cases := []struct {
		name    string
		answers map[string]string
		json    bool
		code    int
		stdout  string
		after   []string
		saved   bool
	}{
		{
			name:   "accepted",
			stdout: "updated item 1\n",
			saved:  true,
		},
		{
			name:    "refused",
			answers: map[string]string{"ANSWER_CI": "refuse"},
			code:    cli.ExitRefused,
			after:   []string{"blanc: ci refused: Session abc has ended"},
		},
		{
			name:    "refused by both plugins",
			answers: map[string]string{"ANSWER_CI": "refuse", "ANSWER_CLAUDE": "refuse"},
			code:    cli.ExitRefused,
			after:   []string{"blanc: ci refused: Session abc has ended", "blanc: claude refused: Session abc has ended"},
		},
		{
			name:    "refused with --json",
			answers: map[string]string{"ANSWER_CI": "refuse"},
			json:    true,
			code:    cli.ExitRefused,
			after:   []string{"blanc: ci refused: Session abc has ended"},
		},
		{
			name:    "failed",
			answers: map[string]string{"ANSWER_CI": "fail"},
			stdout:  "updated item 1\n",
			after:   []string{"blanc: saved without ci's check: session store locked"},
			saved:   true,
		},
		{
			name:    "timed out",
			answers: map[string]string{"ANSWER_CI": "hang"},
			stdout:  "updated item 1\n",
			after:   []string{"blanc: saved without ci's check: timed out after 300ms"},
			saved:   true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := withCheckingPlugins(t)
			for key, value := range tc.answers {
				t.Setenv(key, value)
			}
			h.tty = true
			args := []string{"item", "edit", "1", "--title", "uno"}
			if tc.json {
				args = append(args, "--json")
			}
			if code := h.run(args...); code != tc.code {
				t.Errorf("exit %d, want %d; stderr: %s", code, tc.code, h.Err)
			}
			if got := h.Out.String(); got != tc.stdout {
				t.Errorf("stdout = %q, want %q", got, tc.stdout)
			}
			lines := strings.Split(strings.TrimSuffix(h.Err.String(), "\n"), "\n")
			if len(lines) != len(reports)+len(tc.after) {
				t.Fatalf("stderr lines = %q, want the reports and then %q", lines, tc.after)
			}
			heard := slices.Sorted(slices.Values(lines[:len(reports)]))
			if !slices.Equal(heard, reports) || !slices.Equal(lines[len(reports):], tc.after) {
				t.Errorf("stderr lines = %q, want the reports and then %q", lines, tc.after)
			}
			h.tty = false
			if saved := strings.Contains(h.titles(), "uno"); saved != tc.saved {
				t.Errorf("saved = %v, want %v", saved, tc.saved)
			}
		})
	}
}

func TestChecks_ARefusalOfOneOfSeveralIDsSavesNone(t *testing.T) {
	h := withCheckingPlugins(t)
	t.Setenv("ANSWER_CI", "refuse-2")
	if code := h.run("item", "done", "1", "2", "3"); code != cli.ExitRefused {
		t.Fatalf("exit %d, want %d; stderr: %s", code, cli.ExitRefused, h.Err)
	}
	if !strings.HasSuffix(h.Err.String(), "blanc: item 2: ci refused: Session abc has ended\nblanc: no items were changed\n") {
		t.Errorf("stderr = %s", h.Err)
	}
	var items []struct {
		ID     int    `json:"id"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal([]byte(h.must("item", "ls", "Work", "--json")), &items); err != nil {
		t.Fatal(err)
	}
	statuses := make([]string, len(items))
	for i, it := range items {
		statuses[i] = fmt.Sprintf("%d %s", it.ID, it.Status)
	}
	if want := []string{"1 todo", "2 todo", "3 todo"}; !slices.Equal(statuses, want) {
		t.Errorf("items = %q, want %q", statuses, want)
	}
}

func TestChecks_ARefusalNamesTheItemWhenTheOtherIDsAreSkipped(t *testing.T) {
	h := withCheckingPlugins(t)
	h.must("item", "done", "1")
	t.Setenv("ANSWER_CI", "refuse-2")
	h.terminal()
	if code := h.run("item", "done", "1", "2"); code != cli.ExitRefused {
		t.Fatalf("exit %d, want %d; stderr: %s", code, cli.ExitRefused, h.Err)
	}
	if want := "item 1 is already done\n"; h.Out.String() != want {
		t.Errorf("stdout = %q, want %q", h.Out, want)
	}
	if !strings.HasSuffix(h.Err.String(), "blanc: item 2: ci refused: Session abc has ended\nblanc: no items were changed\n") {
		t.Errorf("stderr = %s", h.Err)
	}
}

// gatePlugin holds every check of an item update until the file go appears
// in $RELEASE, and says it is checking by creating the file checking there.
const gatePlugin = `#!/bin/sh
case "$1" in
describe) echo '{"check":["item.updated"]}' ;;
check) touch "$RELEASE/checking"; while [ ! -e "$RELEASE/go" ]; do sleep 0.01; done ;;
esac
`

func TestChecks_AnItemDeletedDuringTheCheckOfAStatusChangeIsNotFoundWithTheItemHint(t *testing.T) {
	for _, args := range [][]string{
		{"item", "edit", "1", "--status", "done"},
		{"item", "set-status", "1", "done"},
	} {
		t.Run(args[1], func(t *testing.T) {
			testsupport.RequirePOSIX(t)
			release := t.TempDir()
			t.Setenv("RELEASE", release)
			h := newHarness(t)
			h.userConfig("plugins = [\"gate\"]\n" + h.installPlugin("gate", gatePlugin) + "check_timeout = \"20s\"\n")
			h.must("list", "add", "Work")
			h.must("item", "add", "Work", "one")
			other := newHarness(t)
			other.dbPath, other.opener = h.dbPath, h.opener

			code := make(chan int)
			go func() { code <- h.run(args...) }()
			waitForFile(t, filepath.Join(release, "checking"))
			other.must("item", "rm", "1", "--yes")
			if err := os.WriteFile(filepath.Join(release, "go"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
			if got := <-code; got != cli.ExitFailure {
				t.Fatalf("exit %d, want %d; stderr: %s", got, cli.ExitFailure, h.Err)
			}
			if want := "blanc: item \"1\" not found; run 'blanc item ls LIST' to see items\n"; h.Err.String() != want {
				t.Errorf("stderr = %q, want %q", h.Err, want)
			}
		})
	}
}

func waitForFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(path); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s never appeared", path)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
