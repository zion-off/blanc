package e2e_test

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	blancBinEnv = "BLANC_E2E_BIN"
	waitFor     = 5 * time.Second

	startedShortID = "1a2b3c4d"
)

type workspace struct {
	t          *testing.T
	blancBin   string
	root       string
	env        []string
	claudeArgs string
	lines      chan string
}

func newWorkspace(t *testing.T) *workspace {
	t.Helper()
	blancBin := os.Getenv(blancBinEnv)
	if blancBin == "" {
		t.Skipf("%s is not set", blancBinEnv)
	}
	root := t.TempDir()
	w := &workspace{t: t, blancBin: blancBin, root: root, lines: make(chan string, 16), claudeArgs: filepath.Join(root, "claude-args")}
	socket := filepath.Join(root, "inbox.sock")
	w.env = append(os.Environ(),
		fmt.Sprintf("FAKE_PID=%d", os.Getpid()),
		"FAKE_SOCKET="+socket,
		"XDG_CONFIG_HOME="+filepath.Join(root, "config"),
		"XDG_DATA_HOME="+filepath.Join(root, "data"),
		"XDG_STATE_HOME="+filepath.Join(root, "state"),
		"CLAUDE_CONFIG_DIR="+filepath.Join(root, "claude"),
		"BLANC_AUTHOR=",
		"CLAUDE_CODE_SESSION_ID=",
		"CLAUDE_PID=",
		"TMUX_PANE=",
	)
	w.configure()
	w.registerSession("abc")
	return w
}

func (w *workspace) configure() {
	pluginBin := filepath.Join(w.root, "blanc-plugin-claude")
	build := exec.Command("go", "build", "-o", pluginBin, "../cmd/blanc-plugin-claude")
	if out, err := build.CombinedOutput(); err != nil {
		w.t.Fatalf("build the plugin: %v\n%s", err, out)
	}
	fakeClaude := filepath.Join(w.root, "fake-claude")
	script := fmt.Sprintf(`#!/bin/sh
printf '%%s\n' "$@" > %s
id=%s-0000-4000-8000-000000000001
printf '{"sessionId":"%%s","pid":%%s,"name":"bg","cwd":"/w","kind":"bg","status":"idle","messagingSocketPath":"%%s","updatedAt":2}' "$id" "$FAKE_PID" "$FAKE_SOCKET" > "$CLAUDE_CONFIG_DIR/sessions/2.json"
echo "backgrounded · %s · bg"
`, w.claudeArgs, startedShortID, startedShortID)
	w.write(fakeClaude, script, 0o700)

	blancDir := filepath.Join(w.root, "config", "blanc")
	w.write(filepath.Join(blancDir, "config.toml"), fmt.Sprintf("plugins = [\"claude\"]\n[plugin.claude]\ncommand = %q\n", pluginBin), 0o600)
	pluginConfig := fmt.Sprintf("[terminal]\nuse = \"background\"\nfallback = \"\"\n[session]\nclaude_command = %q\n", fakeClaude)
	w.write(filepath.Join(blancDir, "plugins", "claude-code", "config.toml"), pluginConfig, 0o600)
}

func (w *workspace) write(path, body string, mode os.FileMode) {
	w.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		w.t.Fatal(err)
	}
}

func (w *workspace) registerSession(id string) {
	socket := filepath.Join(w.root, "inbox.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		w.t.Fatal(err)
	}
	w.t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			line, _ := bufio.NewReader(conn).ReadString('\n')
			conn.Close()
			w.lines <- line
		}
	}()
	entry := fmt.Sprintf(`{"sessionId":%q,"pid":%d,"name":"e2e","cwd":"/w","kind":"interactive","status":"idle","version":"2.1.352","messagingSocketPath":%q,"updatedAt":1}`, id, os.Getpid(), socket)
	w.write(filepath.Join(w.root, "claude", "sessions", "1.json"), entry, 0o600)
}

func (w *workspace) blanc(args ...string) string {
	w.t.Helper()
	cmd := exec.Command(w.blancBin, args...)
	cmd.Env = w.env
	out, err := cmd.CombinedOutput()
	if err != nil {
		w.t.Fatalf("blanc %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func (w *workspace) received() string {
	w.t.Helper()
	select {
	case line := <-w.lines:
		var msg struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		}
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			w.t.Fatalf("inbox line is not JSON: %v: %s", err, line)
		}
		return msg.Message.Content
	case <-time.After(waitFor):
		w.t.Fatal("no message reached the session inbox")
		return ""
	}
}

func (w *workspace) assertQuiet() {
	w.t.Helper()
	select {
	case line := <-w.lines:
		w.t.Fatalf("unexpected message: %s", line)
	case <-time.After(300 * time.Millisecond):
	}
}

type itemJSON struct {
	Assignee  string            `json:"assignee"`
	UpdatedBy string            `json:"updated_by"`
	Meta      map[string]string `json:"meta"`
}

func (w *workspace) item(id string) itemJSON {
	w.t.Helper()
	var item itemJSON
	if err := json.Unmarshal([]byte(w.blanc("item", "show", id, "--json")), &item); err != nil {
		w.t.Fatal(err)
	}
	return item
}

func TestAssigningAndEditingForwardsToTheSession(t *testing.T) {
	w := newWorkspace(t)
	w.blanc("list", "add", "Work")
	w.blanc("item", "add", "Work", "Write the report", "--notes", "Cover Q3")

	w.blanc("item", "edit", "1", "--assignee", "claude:abc")
	assigned := w.received()
	for _, want := range []string{"blanc assigned you item 1: Write the report", "Cover Q3", "Your identity in blanc is claude:abc."} {
		if !strings.Contains(assigned, want) {
			t.Errorf("assignment message lacks %q:\n%s", want, assigned)
		}
	}
	if got := w.item("1").Meta["claude.delivery"]; got != "written" {
		t.Errorf("claude.delivery = %q", got)
	}

	w.blanc("item", "edit", "1", "--title", "Write the Q3 report")
	changed := w.received()
	if !strings.Contains(changed, "was changed by user") || !strings.Contains(changed, "- title: Write the report -> Write the Q3 report") {
		t.Errorf("change message:\n%s", changed)
	}

	w.blanc("item", "edit", "1", "--author", "claude:abc", "--status", "in-progress")
	w.assertQuiet()

	w.blanc("item", "edit", "1", "--assignee", "")
	if unassigned := w.received(); !strings.Contains(unassigned, "no longer assigned to you") {
		t.Errorf("unassign message:\n%s", unassigned)
	}
}

func TestAMissingSessionIsRecordedOnTheItem(t *testing.T) {
	w := newWorkspace(t)
	w.blanc("list", "add", "Work")
	w.blanc("item", "add", "Work", "Task")
	w.blanc("item", "edit", "1", "--assignee", "claude:gone")
	if got := w.item("1").Meta["claude.delivery"]; got != "failed: no such session" {
		t.Errorf("claude.delivery = %q", got)
	}
}

func TestAssigningToNewStartsASessionAndTellsItWhatToDo(t *testing.T) {
	w := newWorkspace(t)
	cwd := filepath.Join(w.root, "project")
	if err := os.MkdirAll(cwd, 0o700); err != nil {
		t.Fatal(err)
	}
	w.blanc("list", "add", "Work")
	w.blanc("list", "edit", "Work", "--meta", "claude.cwd="+cwd)
	w.blanc("item", "add", "Work", "Write the report")

	w.blanc("item", "edit", "1", "--assignee", "claude:new")

	wantID := startedShortID + "-0000-4000-8000-000000000001"
	if got := w.item("1").Assignee; got != "claude:"+wantID {
		t.Fatalf("assignee = %q, want claude:%s", got, wantID)
	}
	raw, err := os.ReadFile(w.claudeArgs)
	if err != nil {
		t.Fatal(err)
	}
	if args := string(raw); !strings.Contains(args, "--bg\n--name\n") || strings.Contains(args, "--session-id") {
		t.Errorf("claude was started with:\n%s", args)
	}
	first := w.received()
	for _, want := range []string{"blanc assigned you item 1: Write the report", "Your identity in blanc is claude:" + wantID + "."} {
		if !strings.Contains(first, want) {
			t.Errorf("first message lacks %q:\n%s", want, first)
		}
	}
}

func TestACommandRunByASessionIsAuthoredByItWithoutAFlag(t *testing.T) {
	w := newWorkspace(t)
	w.blanc("list", "add", "Work")
	w.blanc("item", "add", "Work", "Task")
	w.blanc("item", "edit", "1", "--assignee", "claude:abc")
	w.received()

	entry := fmt.Sprintf(`{"sessionId":"abc","pid":%d}`, os.Getpid())
	w.write(filepath.Join(w.root, "claude", "sessions", fmt.Sprintf("%d.json", os.Getpid())), entry, 0o600)
	w.env = append(w.env, "CLAUDE_CODE_SESSION_ID=abc", fmt.Sprintf("CLAUDE_PID=%d", os.Getpid()))

	w.blanc("item", "edit", "1", "--status", "in-progress")
	w.assertQuiet()
	if got := w.item("1").UpdatedBy; got != "claude:abc" {
		t.Errorf("updated_by = %q, want claude:abc", got)
	}
}
