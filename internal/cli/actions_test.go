package cli_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/cli"
	"github.com/zion-off/blanc/internal/testsupport"
)

const actionsPlugin = `#!/bin/sh
stdin=$(cat)
if [ "$HANG" = "$1" ]; then echo '{"progress":"Waiting"}'; sleep 30; fi
case "$1" in
describe) [ -n "$PROTOCOL" ] && printf '{"protocol_version":%s}' "$PROTOCOL" ;;
actions)
  echo '{"progress":"Checking session abc"}'
  echo '{"actions":[{"id":"start","label":"Start session"},{"id":"send","label":"Send a note","input":{"prompt":"What to send","default":"the brief"}},{"id":"fail","label":"Fail"},{"id":"quiet","label":"Quiet"},{"id":"reply","label":"Reply","input":{"prompt":"Reply with"}}]}' ;;
run)
  printf '%s' "$stdin" > "$CAPTURE/$2.json"
  case "$2" in
  start) echo '{"progress":"Sending"}'; echo '{"message":"Started session"}' ;;
  send|reply) echo '{"message":"Sent"}' ;;
  fail) echo 'session abc has ended' >&2; exit 1 ;;
  quiet) ;;
  *) echo "no such action: $2" >&2; exit 1 ;;
  esac ;;
esac
`

type actionsSetup struct {
	*harness
	capture string
}

func withActionsPlugin(t *testing.T) actionsSetup {
	t.Helper()
	testsupport.RequirePOSIX(t)
	h := newHarness(t)
	capture := t.TempDir()
	t.Setenv("CAPTURE", capture)
	h.userConfig("plugins = [\"ci\"]\n" + h.installPlugin("ci", actionsPlugin))
	h.must("list", "add", "Work", "--assignee", "ci:abc")
	h.must("item", "add", "Work", "Write the report", "--assignee", "ci:abc")
	h.must("item", "add", "Work", "Nobody's item")
	return actionsSetup{harness: h, capture: capture}
}

func (s actionsSetup) ran() string {
	s.t.Helper()
	runs, err := os.ReadDir(s.capture)
	if err != nil {
		s.t.Fatal(err)
	}
	if len(runs) == 0 {
		return ""
	}
	if len(runs) > 1 {
		s.t.Fatalf("the plugin ran %d actions, want one", len(runs))
	}
	data, err := os.ReadFile(filepath.Join(s.capture, runs[0].Name()))
	if err != nil {
		s.t.Fatal(err)
	}
	var in struct {
		Subject struct {
			Kind       string `json:"kind"`
			AssigneeID string `json:"assignee_id"`
		} `json:"subject"`
		Input *string `json:"input"`
	}
	if err := json.Unmarshal(data, &in); err != nil {
		s.t.Fatal(err)
	}
	got := strings.TrimSuffix(runs[0].Name(), ".json") + " on " + in.Subject.Kind + " " + in.Subject.AssigneeID
	if in.Input != nil {
		got += " with " + *in.Input
	}
	return got
}

var actionSubjects = []struct{ noun, ref string }{{"item", "1"}, {"list", "Work"}}

func TestActions_ListsTheActionsOfTheSubjectWithTheReportsOnStderr(t *testing.T) {
	for _, subject := range actionSubjects {
		t.Run(subject.noun, func(t *testing.T) {
			s := withActionsPlugin(t)
			out := s.must(subject.noun, "actions", subject.ref)
			if want := "start\tStart session\nsend\tSend a note\nfail\tFail\nquiet\tQuiet\nreply\tReply\n"; out != want {
				t.Errorf("stdout = %q, want %q", out, want)
			}
			if !strings.Contains(s.Err.String(), "ci: Checking session abc\n") {
				t.Errorf("stderr = %q, want the plugin's report", s.Err)
			}
		})
	}
}

func TestActions_JSONHasTheSourceIDLabelAndInputOfEachAction(t *testing.T) {
	s := withActionsPlugin(t)
	var got []map[string]any
	if err := json.Unmarshal([]byte(s.must("item", "actions", "1", "--json")), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 5 || got[0]["source"] != "ci" || got[0]["id"] != "start" || got[0]["label"] != "Start session" || got[0]["input"] != nil {
		t.Fatalf("actions = %v", got)
	}
	if input, _ := got[1]["input"].(map[string]any); input["prompt"] != "What to send" || input["default"] != "the brief" {
		t.Fatalf("input of the second action = %v", got[1]["input"])
	}
}

func TestActions_NoActionsIsAnEmptyListThatSucceeds(t *testing.T) {
	s := withActionsPlugin(t)
	if out := s.must("item", "actions", "2", "--json"); strings.TrimSpace(out) != "[]" {
		t.Errorf("JSON = %q, want an empty array", out)
	}
	s.terminal()
	if out := s.must("item", "actions", "2"); out != "" || !strings.Contains(s.Err.String(), "no actions for item 2") {
		t.Errorf("stdout = %q, stderr = %q, want a notice on the terminal", out, s.Err)
	}
}

func TestRun_RunsTheActionOnTheSubject(t *testing.T) {
	for _, subject := range actionSubjects {
		t.Run(subject.noun, func(t *testing.T) {
			s := withActionsPlugin(t)
			out := s.must(subject.noun, "run", subject.ref, "start")
			if out != "Started session\n" || !strings.Contains(s.Err.String(), "ci: Sending\n") {
				t.Errorf("stdout = %q, stderr = %q", out, s.Err)
			}
			if got := s.ran(); got != "start on "+subject.noun+" abc" {
				t.Errorf("the plugin got %q, want the %s", got, subject.noun)
			}
		})
	}
}

func TestRun_AnActionWithoutAMessageIsConfirmedOnATerminal(t *testing.T) {
	s := withActionsPlugin(t)
	if out := s.terminal().must("item", "run", "1", "quiet"); out != "ran \"Quiet\"\n" {
		t.Errorf("stdout = %q, want a confirmation", out)
	}
}

func TestRun_Outcomes(t *testing.T) {
	const listed = "ci: Checking session abc\n"
	cases := []struct {
		name   string
		args   []string
		stdin  string
		ttyIn  bool
		exit   int
		stdout string
		stderr string
		ran    string
	}{
		{name: "JSON", args: []string{"item", "run", "1", "start", "--json"}, stdout: `{"message":"Started session"}` + "\n", stderr: "ci: Sending\n", ran: "start on item abc"},
		{name: "input from the flag", args: []string{"item", "run", "1", "send", "--input", "the draft"}, stdout: "Sent\n", ran: "send on item abc with the draft"},
		{name: "input from the terminal", args: []string{"item", "run", "1", "send"}, ttyIn: true, stdin: "the draft\n", stdout: "Sent\n", stderr: listed + "What to send [the brief]: ", ran: "send on item abc with the draft"},
		{name: "an empty answer takes the default", args: []string{"item", "run", "1", "send"}, ttyIn: true, stdin: "\n", stdout: "Sent\n", stderr: listed + "What to send [the brief]: ", ran: "send on item abc with the brief"},
		{name: "a prompt without a default", args: []string{"item", "run", "1", "reply"}, ttyIn: true, stdin: "thanks\n", stdout: "Sent\n", stderr: listed + "Reply with: ", ran: "reply on item abc with thanks"},
		{name: "no input without a terminal", args: []string{"item", "run", "1", "send"}, stdout: "Sent\n", ran: "send on item abc"},
		{name: "input that is not asked for is passed on", args: []string{"item", "run", "1", "start", "--input", "x"}, stdout: "Started session\n", stderr: "ci: Sending\n", ran: "start on item abc with x"},
		{name: "an unknown action is the plugin's to refuse", args: []string{"item", "run", "1", "stop"}, exit: cli.ExitFailure, stderr: "blanc: ci: no such action: stop\n", ran: "stop on item abc"},
		{name: "an unknown action on a terminal", args: []string{"item", "run", "1", "stop"}, ttyIn: true, exit: cli.ExitFailure, stderr: listed + "blanc: action \"stop\" not found; run 'blanc item actions 1' to see them\n"},
		{name: "an unknown action on a list on a terminal", args: []string{"list", "run", "Work", "stop"}, ttyIn: true, exit: cli.ExitFailure, stderr: listed + "blanc: action \"stop\" not found; run 'blanc list actions Work' to see them\n"},
		{name: "a failed action", args: []string{"item", "run", "1", "fail"}, exit: cli.ExitFailure, stderr: "blanc: ci: session abc has ended\n", ran: "fail on item abc"},
		{name: "an item with no assignee", args: []string{"item", "run", "2", "start"}, exit: cli.ExitFailure, stderr: "blanc: item 2 has no assignee, so no plugin can run \"start\"\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := withActionsPlugin(t)
			s.ttyIn = tc.ttyIn
			s.withStdin(tc.stdin)
			s.expectExit(tc.exit, tc.args...)
			if s.Out.String() != tc.stdout || s.Err.String() != tc.stderr {
				t.Errorf("stdout = %q, stderr = %q; want %q and %q", s.Out, s.Err, tc.stdout, tc.stderr)
			}
			if got := s.ran(); got != tc.ran {
				t.Errorf("the plugin ran %q, want %q", got, tc.ran)
			}
		})
	}
}

func TestActions_FailWhenThePluginIsNotReady(t *testing.T) {
	t.Setenv("PROTOCOL", "3")
	for _, subject := range actionSubjects {
		t.Run(subject.noun, func(t *testing.T) {
			s := withActionsPlugin(t)
			if code := s.run(subject.noun, "actions", subject.ref); code != cli.ExitFailure || s.Err.String() != "blanc: ci: protocol version 3 is not supported\n" {
				t.Errorf("exit %d, stderr %q; want a failure that names the reason", code, s.Err)
			}
		})
	}
}

func TestActions_InterruptStopsThePluginAndExits130(t *testing.T) {
	for _, c := range []struct {
		hang string
		args []string
	}{
		{"actions", []string{"item", "actions", "1"}},
		{"run", []string{"item", "run", "1", "start"}},
	} {
		t.Run(c.hang, func(t *testing.T) {
			s := withActionsPlugin(t)
			t.Setenv("HANG", c.hang)
			errs := s.resetIO().Err
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			exit := make(chan int, 1)
			go func() { exit <- s.runCtx(ctx, c.args...) }()
			testsupport.Eventually(t, "the plugin's report", func() bool { return strings.Contains(errs.String(), "ci: Waiting") })
			cancel()
			select {
			case code := <-exit:
				if code != cli.ExitInterrupted {
					t.Fatalf("exit %d, want %d; stderr %q", code, cli.ExitInterrupted, errs)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("the interrupted command did not exit within 10s")
			}
			if got := errs.String(); !strings.HasSuffix(got, "ci: Waiting\n") || strings.Contains(got, "blanc:") {
				t.Errorf("stderr = %q, want the reports and no error line for an interrupt", got)
			}
		})
	}
}
