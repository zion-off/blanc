package cli_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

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

func TestChecks_ARefusalPartWayThroughSeveralIDsKeepsTheEarlierOnesSaved(t *testing.T) {
	h := withCheckingPlugins(t)
	t.Setenv("ANSWER_CI", "refuse-2")
	if code := h.run("item", "done", "1", "2", "3"); code != cli.ExitRefused {
		t.Fatalf("exit %d, want %d; stderr: %s", code, cli.ExitRefused, h.Err)
	}
	if !strings.HasSuffix(h.Err.String(), "blanc: ci refused: Session abc has ended\n") {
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
	if want := []string{"1 done", "2 todo", "3 todo"}; !slices.Equal(statuses, want) {
		t.Errorf("items = %q, want %q", statuses, want)
	}
}
