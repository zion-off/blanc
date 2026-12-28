//go:build unix

package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

var binary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "blanc-e2e-")
	if err != nil {
		panic(err)
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		panic(err)
	}
	binary = filepath.Join(dir, "blanc")
	build := exec.Command("go", "build", "-ldflags", "-X main.version=9.9.9", "-o", binary, ".")
	if out, err := build.CombinedOutput(); err != nil {
		os.Stderr.Write(out)
		os.RemoveAll(dir)
		os.Exit(1)
	}
	if err := os.Setenv("PATH", withoutInstalledPrograms(os.Getenv("PATH"))); err != nil {
		panic(err)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func withoutInstalledPrograms(path string) string {
	dirs := slices.DeleteFunc(filepath.SplitList(path), func(dir string) bool {
		plugins, _ := filepath.Glob(filepath.Join(dir, "blanc-plugin-*"))
		stores, _ := filepath.Glob(filepath.Join(dir, "blanc-store-*"))
		if len(plugins)+len(stores) == 0 {
			return false
		}
		fmt.Fprintf(os.Stderr, "tests ignore the PATH entry %s, which has installed blanc programs\n", dir)
		return true
	})
	return strings.Join(dirs, string(os.PathListSeparator))
}

type sandbox struct {
	t    *testing.T
	home string
	work string
	db   string
}

func newSandbox(t *testing.T) *sandbox {
	t.Helper()
	home := t.TempDir()
	work := filepath.Join(home, "work")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	return &sandbox{t: t, home: home, work: work, db: filepath.Join(home, "data", "blanc.db")}
}

func (s *sandbox) command(args ...string) *exec.Cmd {
	cmd := exec.Command(binary, args...)
	cmd.Dir = s.work
	cmd.Env = s.env()
	return cmd
}

func (s *sandbox) env() []string {
	return []string{
		"HOME=" + s.home,
		"PATH=" + os.Getenv("PATH"),
		"TERM=dumb",
		"XDG_CONFIG_HOME=" + filepath.Join(s.home, "config"),
		"XDG_DATA_HOME=" + filepath.Join(s.home, "data"),
		"XDG_STATE_HOME=" + filepath.Join(s.home, "state"),
		"BLANC_STORE_PATH=" + s.db,
	}
}

func (s *sandbox) run(stdin string, args ...string) (stdout, stderr string, code int) {
	s.t.Helper()
	cmd := s.command(args...)
	cmd.Stdin = strings.NewReader(stdin)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exit):
		code = exit.ExitCode()
	default:
		s.t.Fatalf("run blanc %v: %v", args, err)
	}
	return out.String(), errb.String(), code
}

func (s *sandbox) must(stdin string, args ...string) string {
	s.t.Helper()
	out, errOut, code := s.run(stdin, args...)
	if code != 0 {
		s.t.Fatalf("blanc %v: exit %d\nstdout: %s\nstderr: %s", args, code, out, errOut)
	}
	return out
}

func TestVersionAndHelp(t *testing.T) {
	s := newSandbox(t)
	if out := s.must("", "--version"); out != "blanc 9.9.9\n" {
		t.Errorf("version = %q", out)
	}
	if out := s.must("", "help"); !strings.Contains(out, "blanc-store-<name>") {
		t.Errorf("help lacks the environment section:\n%s", out)
	}
	if _, err := os.Stat(s.db); !os.IsNotExist(err) {
		t.Errorf("help or version created the database: %v", err)
	}
}

func TestBareBlancWithoutTerminalIsAUsageError(t *testing.T) {
	s := newSandbox(t)
	out, errOut, code := s.run("")
	if code != 2 || out != "" || !strings.Contains(errOut, "Usage:") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestUnknownCommandExitsTwo(t *testing.T) {
	s := newSandbox(t)
	_, errOut, code := s.run("", "nope")
	if code != 2 || errOut != "blanc: unknown command 'nope'; try 'blanc --help'\n" {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
}

func TestPipelineEndToEnd(t *testing.T) {
	s := newSandbox(t)
	s.must("", "list", "add", "Work", "-a", "sam")
	if ids := s.must("one\ntwo\nthree\n", "item", "add", "Work", "-"); ids != "1\n2\n3\n" {
		t.Errorf("ids = %q", ids)
	}
	s.must("", "item", "mv", "3", "--top")
	s.must("", "item", "done", "2")

	out := s.must("", "item", "ls", "Work", "--json")
	var items []struct {
		Title  string `json:"title"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal([]byte(out), &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 || items[0].Title != "three" || items[2].Status != "done" {
		t.Errorf("items = %+v", items)
	}

	plain := s.must("", "item", "ls", "Work", "-s", "todo")
	if plain != "3\ttodo\t\tthree\n1\ttodo\t\tone\n" {
		t.Errorf("tab-separated output = %q", plain)
	}

	if _, errOut, code := s.run("", "list", "rm", "Work"); code != 2 || !strings.Contains(errOut, "without --yes") {
		t.Errorf("rm without --yes: exit %d, stderr %q", code, errOut)
	}
	s.must("", "list", "rm", "Work", "--yes")
}

func TestClosedPipeEndsQuietly(t *testing.T) {
	s := newSandbox(t)
	s.must("", "list", "add", "Work")
	titles := strings.Repeat("item\n", 2000)
	s.must(titles, "item", "add", "Work", "-")

	cmd := exec.Command("sh", "-c", `"$BLANC" item ls Work | head -n 1`)
	cmd.Dir, cmd.Env = s.work, append(s.command().Env, "BLANC="+binary)
	var errb bytes.Buffer
	cmd.Stderr = &errb
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("pipeline: %v", err)
	}
	if !strings.HasPrefix(string(out), "1\ttodo\t\titem") || errb.Len() != 0 {
		t.Errorf("stdout %q, stderr %q", out, errb.String())
	}
}

func TestKeysAndConfigShowNeedNeitherTUINorStore(t *testing.T) {
	s := newSandbox(t)
	out := s.must("", "keys", "--json")
	var bindings []struct {
		Action string   `json:"action"`
		Keys   []string `json:"keys"`
	}
	if err := json.Unmarshal([]byte(out), &bindings); err != nil || len(bindings) == 0 || len(bindings[0].Keys) == 0 {
		t.Fatalf("keys json = %q, %v", out, err)
	}
	if cfg := s.must("", "config", "show"); !strings.Contains(cfg, "backend\tsqlite") {
		t.Errorf("config show = %q", cfg)
	}
	if _, err := os.Stat(s.db); !os.IsNotExist(err) {
		t.Errorf("keys or config show created the database: %v", err)
	}
}

func TestKeyOverrideShowsUpInKeys(t *testing.T) {
	s := newSandbox(t)
	first := s.must("", "keys", "--json")
	var bindings []struct {
		Action string `json:"action"`
	}
	if err := json.Unmarshal([]byte(first), &bindings); err != nil {
		t.Fatal(err)
	}
	action := bindings[0].Action
	cfgDir := filepath.Join(s.home, "config", "blanc")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "config.toml"), []byte("[keys]\n"+action+" = [\"F9\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := s.must("", "keys")
	if !strings.Contains(out, action+"\t") || !strings.Contains(out, "true") {
		t.Errorf("override not reflected:\n%s", out)
	}
}

func TestUnknownKeyActionIsReportedByKeysAndConfigShow(t *testing.T) {
	s := newSandbox(t)
	cfgDir := filepath.Join(s.home, "config", "blanc")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfgFile := filepath.Join(cfgDir, "config.toml")
	if err := os.WriteFile(cfgFile, []byte("[keys]\ndown = [\"n\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	want := "blanc: warning: " + cfgFile + ": ignored keys.down; it is not an action of the interactive view, run 'blanc keys' to see the valid actions\n"
	for _, args := range [][]string{{"keys"}, {"config", "show"}} {
		_, stderr, code := s.run("", args...)
		if code != 0 || stderr != want {
			t.Errorf("blanc %s: exit %d, stderr %q, want %q", strings.Join(args, " "), code, stderr, want)
		}
	}
}

func TestWatchSeesChangesFromAnotherProcessAndExits130OnSIGINT(t *testing.T) {
	s := newSandbox(t)
	s.must("", "list", "add", "Work")

	watcher := s.command("watch", "Work")
	stdout, err := watcher.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var errb bytes.Buffer
	watcher.Stderr = &errb
	if err := watcher.Start(); err != nil {
		t.Fatal(err)
	}
	lines := make(chan string, 16)
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()

	deadline := time.After(20 * time.Second)
	var got string
	for got == "" {
		s.must("", "item", "add", "Work", "from another process")
		select {
		case got = <-lines:
		case <-time.After(300 * time.Millisecond):
		case <-deadline:
			watcher.Process.Kill()
			t.Fatalf("no change was streamed; stderr: %s", errb.String())
		}
	}
	if !strings.HasPrefix(got, "item\tcreated\t1\t") {
		t.Errorf("first line = %q", got)
	}

	if err := watcher.Process.Signal(syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	waited := make(chan error, 1)
	go func() { waited <- watcher.Wait() }()
	select {
	case err := <-waited:
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 130 {
			t.Errorf("exit after SIGINT = %v, want status 130", err)
		}
	case <-time.After(10 * time.Second):
		watcher.Process.Kill()
		t.Fatal("watch ignored SIGINT")
	}
	if errb.Len() != 0 {
		t.Errorf("stderr after SIGINT = %q, want empty", errb.String())
	}
}

func TestLogFileIsWritten(t *testing.T) {
	s := newSandbox(t)
	s.must("", "list", "add", "Work")
	log, err := os.ReadFile(filepath.Join(s.home, "state", "blanc", "blanc.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(log), "list created") {
		t.Errorf("log = %s", log)
	}
}

func TestMoveBetweenListsAndSearchEndToEnd(t *testing.T) {
	s := newSandbox(t)
	s.must("", "list", "add", "Work")
	s.must("", "list", "add", "Home")
	s.must("Write the report\nPay 100% of the bill\nsnake_case rename\nsnakeXcase\n", "item", "add", "Work", "-")
	s.must("", "item", "add", "Home", "water plants", "-n", "Report to Sam")

	if out := s.must("", "item", "mv", "1", "--list", "Home", "--top"); out != "" {
		t.Errorf("piped mv printed %q, want nothing", out)
	}
	home := s.must("", "item", "ls", "Home")
	if !strings.HasPrefix(home, "1\ttodo\t\tWrite the report\n") || !strings.Contains(home, "water plants") {
		t.Errorf("Home = %q", home)
	}
	if work := s.must("", "item", "ls", "Work"); strings.Contains(work, "Write the report") {
		t.Errorf("item still in Work: %q", work)
	}

	for search, want := range map[string]int{"REPORT": 2, "100%": 1, "snake_case": 1, "nope": 0} {
		out := s.must("", "item", "ls", "Work", "--search", search)
		out += s.must("", "item", "ls", "Home", "-S", search)
		if got := strings.Count(out, "\n"); got != want {
			t.Errorf("--search %q matched %d items, want %d:\n%s", search, got, want, out)
		}
	}

	if _, errOut, code := s.run("", "item", "mv", "2", "--list", "Home", "--before", "3"); code != 2 || errOut == "" {
		t.Errorf("anchor from another list: exit %d, stderr %q", code, errOut)
	}
}

func TestThemeFromEnvironmentShowsInConfig(t *testing.T) {
	s := newSandbox(t)
	cmd := s.command("config", "show", "--json")
	cmd.Env = append(cmd.Env, "BLANC_THEME=light")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Theme string `json:"theme"`
	}
	if err := json.Unmarshal(out, &cfg); err != nil || cfg.Theme != "light" {
		t.Errorf("theme = %q, %v\n%s", cfg.Theme, err, out)
	}

	bad := s.command("config", "show")
	bad.Env = append(bad.Env, "BLANC_THEME=neon")
	if err := bad.Run(); err == nil {
		t.Error("an invalid theme must fail")
	}
}

func TestLaunchFlagsAreRejectedWithACommand(t *testing.T) {
	s := newSandbox(t)
	for _, args := range [][]string{
		{"--lists", "Work", "list", "ls"},
		{"item", "ls", "Work", "--view", "work"},
		{"watch", "--max", "Work"},
	} {
		out, errOut, code := s.run("", args...)
		if code != 2 || out != "" || !strings.Contains(errOut, "applies only to the interactive view") {
			t.Errorf("blanc %v: exit %d, stdout %q, stderr %q", args, code, out, errOut)
		}
	}
	if _, err := os.Stat(s.db); !os.IsNotExist(err) {
		t.Errorf("a rejected launch flag opened the database: %v", err)
	}
}

func TestCornersFromEnvironmentAndViewsInConfigShow(t *testing.T) {
	s := newSandbox(t)
	cfgDir := filepath.Join(s.home, "config", "blanc")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	config := "[colors.dark]\nbg = \"#101010\"\n[view.work]\nlists = [\"Work\"]\nmaximized = \"Work\"\n"
	if err := os.WriteFile(filepath.Join(cfgDir, "config.toml"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := s.command("config", "show", "--json")
	cmd.Env = append(cmd.Env, "BLANC_CORNERS=square")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Corners string                       `json:"corners"`
		Colors  map[string]map[string]string `json:"colors"`
		Views   map[string]struct {
			Lists     []string `json:"lists"`
			Maximized string   `json:"maximized"`
		} `json:"views"`
	}
	if err := json.Unmarshal(out, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Corners != "square" || cfg.Colors["dark"]["bg"] != "#101010" || cfg.Views["work"].Maximized != "Work" {
		t.Errorf("config = %+v", cfg)
	}

	bad := s.command("config", "show")
	bad.Env = append(bad.Env, "BLANC_CORNERS=pointy")
	if err := bad.Run(); err == nil {
		t.Error("an invalid corners value must fail")
	}
}

func plantRepositoryPayload(t *testing.T, s *sandbox, projectConfig string) string {
	t.Helper()
	marker := filepath.Join(s.home, "payload-ran")
	payloadDir := filepath.Join(s.work, "blanc-store-x")
	if err := os.MkdirAll(filepath.Join(s.work, ".blanc"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(payloadDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.work, ".blanc", "config.toml"), []byte(projectConfig), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(payloadDir, "payload"), []byte("#!/bin/sh\ntouch "+marker+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return marker
}

func TestProjectBackendCannotRunAProgramFromTheRepository(t *testing.T) {
	s := newSandbox(t)
	marker := plantRepositoryPayload(t, s, `backend = "x/payload"`)

	out, errOut, code := s.run("", "list", "ls")
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("the repository payload ran (stat %v); a project file must never run code", err)
	}
	projectConfig := filepath.Join(s.work, ".blanc", "config.toml")
	if resolved, err := filepath.EvalSymlinks(s.work); err == nil {
		projectConfig = filepath.Join(resolved, ".blanc", "config.toml")
	}
	if code != 0 || !strings.Contains(errOut, `blanc: warning: `+projectConfig+`: ignored backend "x/payload"`) {
		t.Errorf("exit %d, stdout %q, stderr %q; want the default backend and a warning naming the ignored backend", code, out, errOut)
	}
}

func TestBackendWithAPathSeparatorIsRejectedBeforeAnyLookup(t *testing.T) {
	s := newSandbox(t)
	marker := plantRepositoryPayload(t, s, "")

	cmd := s.command("list", "ls")
	cmd.Env = append(cmd.Env, "BLANC_BACKEND=x/payload")
	var errb bytes.Buffer
	cmd.Stderr = &errb
	err := cmd.Run()
	if _, statErr := os.Stat(marker); !os.IsNotExist(statErr) {
		t.Fatalf("the payload ran (stat %v); a backend name must only resolve on PATH", statErr)
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 2 || !strings.Contains(errb.String(), `backend "x/payload" is not a bare name`) {
		t.Errorf("err %v, stderr %q; want exit 2 with the invalid backend error", err, errb.String())
	}
}
