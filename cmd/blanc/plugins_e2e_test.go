//go:build unix

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/cli"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/testsupport"
	"github.com/zion-off/blanc/internal/xdg"
)

func (s *sandbox) pluginCommand(bin string, args ...string) *exec.Cmd {
	cmd := s.command(args...)
	cmd.Env = slices.DeleteFunc(cmd.Env, func(entry string) bool { return strings.HasPrefix(entry, "BLANC_STORE_PATH=") })
	cmd.Env = append(cmd.Env, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return cmd
}

func (s *sandbox) withPlugins(bin string) func(args ...string) string {
	return func(args ...string) string {
		s.t.Helper()
		out, err := s.pluginCommand(bin, args...).CombinedOutput()
		if err != nil {
			s.t.Fatalf("blanc %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
}

func examplePlugin(t *testing.T) string {
	t.Helper()
	page, err := os.ReadFile(filepath.Join("..", "..", "docs", "plugin-protocol.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, example, ok := strings.Cut(string(page), "\n## Example\n")
	if !ok {
		t.Fatal("the protocol page has no Example section")
	}
	_, code, ok := strings.Cut(example, "```sh\n")
	if !ok {
		t.Fatal("the Example section has no sh code block")
	}
	code, _, ok = strings.Cut(code, "```")
	if !ok {
		t.Fatal("the sh code block of the Example section is not closed")
	}
	return code
}

func TestPlugin_TheExampleOfTheProtocolPageWorks(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("the example plugin needs jq")
	}
	s := newSandbox(t)
	bin := t.TempDir()
	testsupport.InstallPlugin(t, bin, "ci", examplePlugin(t))
	s.writeUserConfig(`plugins = ["ci"]` + "\n")
	run := s.withPlugins(bin)
	logPath := filepath.Join(s.home, "state", "blanc", "blanc.log")
	lines := func() []string {
		t.Helper()
		log, err := os.ReadFile(logPath)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(log), "plugin call failed") {
			t.Errorf("the example plugin failed:\n%s", log)
		}
		var found []string
		for _, line := range strings.Split(string(log), "\n") {
			if _, said, ok := strings.Cut(line, `stderr="`); ok {
				said, _, _ = strings.Cut(said, `"`)
				found = append(found, said)
			}
		}
		return found
	}
	expect := func(step string, want ...string) {
		t.Helper()
		if got := lines(); strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("after %s the plugin printed %q, want %q", step, got, want)
		}
	}
	assigned := "assigned to build: Write the report"
	run("list", "add", "Work")
	run("item", "add", "Work", "Write the report", "--assignee", "ci:build")
	expect("assigning the item", assigned)
	run("item", "edit", "1", "--status", "done")
	expect("changing its status", assigned)
	run("item", "edit", "1", "--assignee", "bob")
	expect("reassigning it to bob", assigned)
	run("list", "edit", "Work", "--assignee", "ci:docs")
	expect("assigning the list", assigned, "assigned to docs: Work")
}

const recordingPlugin = `#!/bin/sh
dir=$(dirname "$0")
echo "$*|$BLANC_AUTHOR|$BLANC_IN_HOOK|$BLANC_BIN|$BLANC_BACKEND|$BLANC_STORE_PATH" >> "$dir/calls"
case "$1" in
describe)
  echo '{"version":"4.5.6","subscribe":["list.created"]}'
  ;;
event)
  payload=$(cat)
  printf '%s\n' "$payload" >> "$dir/events"
  case "$payload" in
  '{"event":"item.created"'*)
    id=$(printf '%s' "$payload" | sed -n 's/.*"item":{"id":\([0-9]*\).*/\1/p')
    "$BLANC_BIN" item edit "$id" --title "renamed by the plugin"
    ;;
  esac
  ;;
esac
`

type recordedEvent struct {
	Event  string `json:"event"`
	Author string `json:"author"`
	Item   *struct {
		Title    string `json:"title"`
		Assignee string `json:"assignee"`
	} `json:"item"`
	List *struct {
		Name string `json:"name"`
	} `json:"list"`
	Before *struct {
		Item *struct {
			Assignee string `json:"assignee"`
		} `json:"item"`
	} `json:"before"`
	Changed          []string `json:"changed"`
	AssigneeID       *string  `json:"assignee_id"`
	BeforeAssigneeID *string  `json:"before_assignee_id"`
	ProtocolVersion  int      `json:"protocol_version"`
}

func readLines(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var lines []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	return lines
}

func TestPlugin_ReceivesItsEventsWithTheSettingsInEffect(t *testing.T) {
	s := newSandbox(t)
	bin := t.TempDir()
	testsupport.InstallPlugin(t, bin, "rec", recordingPlugin)
	s.writeUserConfig("plugins = [\"rec\"]\n\n[store.sqlite]\npath = \"~/data/blanc.db\"\n")
	run := s.withPlugins(bin)
	run("list", "add", "Work")
	run("item", "add", "Work", "Write the report", "--assignee", "rec:x")
	run("item", "edit", "1", "--assignee", "sam")

	if shown := run("item", "show", "1"); !strings.Contains(shown, "renamed by the plugin") {
		t.Errorf("the plugin's blanc command did not change the item:\n%s", shown)
	}

	var events []recordedEvent
	for _, line := range readLines(t, filepath.Join(bin, "events")) {
		var e recordedEvent
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatalf("event payload %q: %v", line, err)
		}
		events = append(events, e)
	}
	var names []string
	for _, e := range events {
		names = append(names, e.Event+" by "+e.Author)
	}
	if got := strings.Join(names, ", "); got != "list.created by user, item.created by user, item.updated by user" {
		t.Fatalf("received %s; the rename by plugin:rec must not come back to it", got)
	}
	subscribed, created, unassigned := events[0], events[1], events[2]
	if subscribed.List == nil || subscribed.List.Name != "Work" || subscribed.AssigneeID == nil || *subscribed.AssigneeID != "" || *subscribed.BeforeAssigneeID != "" || subscribed.Before != nil {
		t.Errorf("subscribed event = %+v", subscribed)
	}
	if *created.AssigneeID != "x" || *created.BeforeAssigneeID != "" || created.Before != nil || created.Changed != nil || created.ProtocolVersion != 1 {
		t.Errorf("created event = %+v", created)
	}
	if *unassigned.AssigneeID != "" || *unassigned.BeforeAssigneeID != "x" || unassigned.Before == nil || unassigned.Before.Item.Assignee != "rec:x" ||
		unassigned.Item.Assignee != "sam" || strings.Join(unassigned.Changed, ",") != "assignee" {
		t.Errorf("unassigned event = %+v", unassigned)
	}

	describes := 0
	calls := readLines(t, filepath.Join(bin, "calls"))
	for _, call := range calls {
		fields := strings.Split(call, "|")
		if fields[0] == "describe" {
			describes++
		}
		if want := []string{"plugin:rec", "1", binary, "sqlite", s.db}; strings.Join(fields[1:], "|") != strings.Join(want, "|") {
			t.Errorf("%s call saw %q, want %q", fields[0], fields[1:], want)
		}
	}
	if describes != 1 {
		t.Errorf("described %d times across the processes, want once", describes)
	}
	if _, err := os.Stat(filepath.Join(s.home, "state", "blanc", "plugins.json")); err != nil {
		t.Errorf("no describe cache in the state directory: %v", err)
	}

	var cfg struct {
		Plugins []struct {
			Name      string   `json:"name"`
			Path      string   `json:"path"`
			Version   string   `json:"version"`
			Subscribe []string `json:"subscribe"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal([]byte(run("config", "show", "--json")), &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Plugins) != 1 || cfg.Plugins[0].Name != "rec" || cfg.Plugins[0].Path != filepath.Join(bin, "blanc-plugin-rec") ||
		cfg.Plugins[0].Version != "4.5.6" || strings.Join(cfg.Plugins[0].Subscribe, ",") != "list.created" {
		t.Errorf("config show plugins = %+v", cfg.Plugins)
	}

	run("--store-opt", "path=relative.db", "list", "add", "Elsewhere")
	work, err := filepath.EvalSymlinks(s.work)
	if err != nil {
		t.Fatal(err)
	}
	relative := readLines(t, filepath.Join(bin, "calls"))[len(calls):]
	if len(relative) != 1 || !strings.HasSuffix(relative[0], "|sqlite|"+filepath.Join(work, "relative.db")) {
		t.Errorf("with a relative --store-opt path the plugin saw %q, want the absolute %s", relative, filepath.Join(work, "relative.db"))
	}
}

const slowSuggestPlugin = `#!/bin/sh
case "$1" in
suggest)
  sleep 1
  echo '{"suggestions":[{"id":"api","label":"From the API"}]}'
  ;;
esac
`

func (s *sandbox) openInProcess(bin string) cli.Runtime {
	s.t.Helper()
	for _, entry := range os.Environ() {
		if key, _, _ := strings.Cut(entry, "="); strings.HasPrefix(key, "BLANC_") {
			s.t.Setenv(key, "")
			os.Unsetenv(key)
		}
	}
	for _, entry := range s.env() {
		key, value, _ := strings.Cut(entry, "=")
		s.t.Setenv(key, value)
	}
	s.t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	s.t.Chdir(s.work)
	rt, closer, err := newOpener(xdg.System(), io.Discard).Open(context.Background(), cli.OpenRequest{})
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(func() { closer.Close() })
	return rt
}

func TestPlugin_ASlowPluginsSuggestionsAreNotCutOff(t *testing.T) {
	s := newSandbox(t)
	bin := t.TempDir()
	testsupport.InstallPlugin(t, bin, "slow", slowSuggestPlugin)
	s.writeUserConfig(`plugins = ["slow"]` + "\n")
	rt := s.openInProcess(bin)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var updates []app.SuggestionUpdate
	for u := range rt.Services.Assignees.Suggest(ctx, app.ItemSubject(domain.Item{}), "") {
		updates = append(updates, u)
	}
	if ctx.Err() != nil {
		t.Fatal("the suggestion stream did not close within 10s")
	}
	if len(updates) < 2 || !updates[0].Loading || len(updates[0].All) != 0 {
		t.Fatalf("updates = %+v, want a loading update first while the plugin answers", updates)
	}
	last := updates[len(updates)-1]
	want := app.Suggestion{Assignee: "slow:api", Label: "From the API"}
	if last.Loading || last.Err != nil || len(last.All) != 1 || last.All[0] != want {
		t.Errorf("last update = %+v, want the slow plugin's %+v", last, want)
	}
	log, err := os.ReadFile(filepath.Join(s.home, "state", "blanc", "blanc.log"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(log), "plugin call failed") {
		t.Errorf("the slow plugin was cut off:\n%s", log)
	}
}

func TestPlugin_RunPrintsEachReportWhileThePluginWorks(t *testing.T) {
	s := newSandbox(t)
	bin, release := t.TempDir(), t.TempDir()
	testsupport.InstallPlugin(t, bin, "ci", testsupport.ReportingPlugin)
	s.writeUserConfig("plugins = [\"ci\"]\n\n[plugin.ci]\ntimeout = \"10s\"\n")
	run := s.withPlugins(bin)
	run("list", "add", "Work")
	run("item", "add", "Work", "Write the report", "--assignee", "ci:abc")
	cmd := s.pluginCommand(bin, "item", "run", "1", "go")
	cmd.Env = append(cmd.Env, "RELEASE="+release)
	var stdout strings.Builder
	cmd.Stdout = &stdout
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewScanner(stderr)
	for _, report := range []string{"actions one", "actions two", "run one", "run two"} {
		if !lines.Scan() || lines.Text() != "ci: "+report {
			t.Fatalf("stderr line = %q, want the report %q while the plugin waits", lines.Text(), report)
		}
		if err := os.WriteFile(filepath.Join(release, report), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := cmd.Wait(); err != nil || stdout.String() != "Ran\n" {
		t.Fatalf("blanc item run = %v, stdout %q", err, stdout.String())
	}
}

func TestPlugin_ACheckDecidesWhetherTheCommandSaves(t *testing.T) {
	cases := []struct {
		check  string
		title  string
		stderr string
		code   int
	}{
		{"accept", "Write the summary", "ci: Looking up session abc\n", 0},
		{"refuse", "Write the report", "ci: Looking up session abc\nblanc: ci refused: Session abc has ended\n", 3},
		{"hang", "Write the summary", "ci: Looking up session abc\nblanc: saved without ci's check: timed out after 500ms\n", 0},
	}
	for _, tc := range cases {
		t.Run(tc.check, func(t *testing.T) {
			s := newSandbox(t)
			bin := t.TempDir()
			testsupport.InstallPlugin(t, bin, "ci", testsupport.CheckingPlugin)
			s.writeUserConfig("plugins = [\"ci\"]\n\n[plugin.ci]\ncheck_timeout = \"500ms\"\n")
			run := s.withPlugins(bin)
			run("list", "add", "Work")
			run("item", "add", "Work", "Write the report")
			cmd := s.pluginCommand(bin, "item", "edit", "1", "--title", "Write the summary")
			cmd.Env = append(cmd.Env, "ANSWER_CI="+tc.check)
			var stderr strings.Builder
			cmd.Stderr = &stderr
			started := time.Now()
			cmd.Run()
			if code := cmd.ProcessState.ExitCode(); code != tc.code || stderr.String() != tc.stderr {
				t.Errorf("exit %d with stderr %q, want %d with %q", code, stderr.String(), tc.code, tc.stderr)
			}
			if elapsed := time.Since(started); elapsed > 5*time.Second {
				t.Errorf("the command took %v; the check outlived its check_timeout", elapsed)
			}
			if got := run("item", "show", "1", "--json"); !strings.Contains(got, `"title":"`+tc.title+`"`) {
				t.Errorf("item = %s, want the title %q", got, tc.title)
			}
		})
	}
}
