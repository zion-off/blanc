package session_test

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/zion-off/blanc/plugins/claude-code/internal/session"
)

type fakeProber struct {
	alive   map[int]bool
	sockets map[string]bool
}

func (f fakeProber) ProcessAlive(pid int) bool { return f.alive[pid] }
func (f fakeProber) IsSocket(path string) bool { return f.sockets[path] }

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func writeEntry(t *testing.T, dir, file, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func entryJSON(id string, pid int, socket string, updated int64) string {
	return `{"sessionId":"` + id + `","pid":` + strconv.Itoa(pid) + `,"name":"n-` + id + `","cwd":"/w","kind":"interactive","status":"idle","version":"2.1.352","messagingSocketPath":"` + socket + `","tmux":"work:@1.%2","updatedAt":` + strconv.FormatInt(updated, 10) + `}`
}

func TestLive_ListsRunningSessionsNewestFirstAndHidesTheRest(t *testing.T) {
	dir := t.TempDir()
	writeEntry(t, dir, "1.json", entryJSON("a", 1, "/s/1.sock", 1000))
	writeEntry(t, dir, "2.json", entryJSON("b", 2, "/s/2.sock", 3000))
	writeEntry(t, dir, "3.json", entryJSON("dead", 3, "/s/3.sock", 2000))
	writeEntry(t, dir, "4.json", entryJSON("stale", 4, "/s/4.sock", 2000))
	writeEntry(t, dir, "5.json", entryJSON("noinbox", 5, "", 2000))
	writeEntry(t, dir, "bad.json", "{not json")
	writeEntry(t, dir, "1.0abc.key", "secret")
	probe := fakeProber{
		alive:   map[int]bool{1: true, 2: true, 4: true, 5: true},
		sockets: map[string]bool{"/s/1.sock": true, "/s/2.sock": true, "/s/3.sock": true},
	}
	live, err := session.NewRegistry(dir, probe, quiet()).Live()
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, s := range live {
		ids = append(ids, s.ID)
	}
	if len(ids) != 2 || ids[0] != "b" || ids[1] != "a" {
		t.Errorf("live = %v", ids)
	}
	if live[0].Tmux != "work:@1.%2" || live[0].Version != "2.1.352" || live[0].Cwd != "/w" {
		t.Errorf("session = %+v", live[0])
	}
}

func TestLive_AMissingRegistryIsEmpty(t *testing.T) {
	live, err := session.NewRegistry(filepath.Join(t.TempDir(), "none"), fakeProber{}, quiet()).Live()
	if err != nil || len(live) != 0 {
		t.Errorf("live = %v, %v", live, err)
	}
}

func TestFind_DistinguishesTheReasonASessionCannotBeReached(t *testing.T) {
	dir := t.TempDir()
	writeEntry(t, dir, "1.json", entryJSON("ok", 1, "/s/1.sock", 1))
	writeEntry(t, dir, "2.json", entryJSON("dead", 2, "/s/2.sock", 1))
	writeEntry(t, dir, "3.json", entryJSON("noinbox", 3, "", 1))
	writeEntry(t, dir, "4.json", entryJSON("deadnoinbox", 4, "", 1))
	probe := fakeProber{alive: map[int]bool{1: true, 3: true}, sockets: map[string]bool{"/s/1.sock": true}}
	registry := session.NewRegistry(dir, probe, quiet())
	tests := []struct {
		id   string
		want error
	}{
		{"ok", nil},
		{"dead", session.ErrNotLive},
		{"noinbox", session.ErrNoInbox},
		{"deadnoinbox", session.ErrNotLive},
		{"missing", session.ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			if _, err := registry.Find(tt.id); !errors.Is(err, tt.want) {
				t.Errorf("Find(%q) error = %v, want %v", tt.id, err, tt.want)
			}
		})
	}
}

func TestConfigDir_PrefersTheSettingThenTheEnvironmentThenHome(t *testing.T) {
	home := func() (string, error) { return "/h", nil }
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	tests := []struct {
		name, configured string
		env              map[string]string
		want             string
	}{
		{"setting", "/c", map[string]string{"CLAUDE_CONFIG_DIR": "/e"}, "/c"},
		{"environment", "", map[string]string{"CLAUDE_CONFIG_DIR": "/e"}, "/e"},
		{"home", "", nil, "/h/.claude"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := session.ConfigDir(tt.configured, env(tt.env), home)
			if err != nil || got != tt.want {
				t.Errorf("ConfigDir() = %q, %v", got, err)
			}
		})
	}
}

func TestConfigDir_ReportsAHomeDirectoryItCannotFind(t *testing.T) {
	failure := errors.New("no home")
	_, err := session.ConfigDir("", func(string) string { return "" }, func() (string, error) { return "", failure })
	if !errors.Is(err, failure) {
		t.Errorf("error = %v", err)
	}
}

func TestRegistryAndTranscriptDirs_LiveInTheConfigDirectory(t *testing.T) {
	if got := session.RegistryDir("/c"); got != "/c/sessions" {
		t.Errorf("RegistryDir() = %q", got)
	}
	if got := session.TranscriptsDir("/c"); got != "/c/projects" {
		t.Errorf("TranscriptsDir() = %q", got)
	}
}

func TestFindByPrefix_FindsExactlyOneSession(t *testing.T) {
	dir := t.TempDir()
	writeEntry(t, dir, "1.json", entryJSON("62b4d509-aaaa", 1, "/s/1.sock", 1))
	writeEntry(t, dir, "2.json", entryJSON("62b4ffff-bbbb", 2, "/s/2.sock", 1))
	writeEntry(t, dir, "3.json", entryJSON("62b4ffff-cccc", 3, "/s/3.sock", 1))
	registry := session.NewRegistry(dir, fakeProber{}, quiet())
	if found, err := registry.FindByPrefix("62b4d509"); err != nil || found.ID != "62b4d509-aaaa" {
		t.Errorf("unique prefix = %+v, %v", found, err)
	}
	if _, err := registry.FindByPrefix("62b4ffff"); !errors.Is(err, session.ErrAmbiguous) {
		t.Errorf("shared prefix error = %v", err)
	}
	if _, err := registry.FindByPrefix("deadbeef"); !errors.Is(err, session.ErrNotFound) {
		t.Errorf("unknown prefix error = %v", err)
	}
}
