//go:build unix

package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

const acmeRepo = "zion-off/blanc-plugin-acme"

type published struct {
	tag     string
	name    string
	version string
	data    []byte
	sums    string
}

func (p published) archiveName() string {
	return fmt.Sprintf("blanc-plugin-%s_%s_%s_%s.tar.gz", p.name, p.version, runtime.GOOS, runtime.GOARCH)
}

type releaseServer struct {
	*httptest.Server
	mu        sync.Mutex
	repos     map[string][]published
	holding   atomic.Bool
	release   chan struct{}
	downloads atomic.Int32
}

func stubPlugin(version string) string {
	return "#!/bin/sh\nprintf '{\"protocol_version\":1,\"version\":\"" + version + "\"}'\n"
}

func tarball(t *testing.T, root, name, program string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	files := []struct {
		name, body string
		mode       int64
	}{{"README.md", "readme", 0o644}, {"blanc-plugin-" + name, program, 0o755}}
	for _, f := range files {
		if err := tw.WriteHeader(&tar.Header{Name: root + "/" + f.name, Typeflag: tar.TypeReg, Mode: f.mode, Size: int64(len(f.body))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(f.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func newReleaseServer(t *testing.T, claudeVersions ...string) *releaseServer {
	t.Helper()
	rs := &releaseServer{repos: map[string][]published{}, release: make(chan struct{})}
	for _, v := range claudeVersions {
		rs.publish(t, "zion-off/blanc", "plugins/claude-code", "claude", v)
	}
	rs.Server = httptest.NewServer(http.HandlerFunc(rs.serve))
	t.Cleanup(func() {
		close(rs.release)
		rs.Close()
	})
	return rs
}

func (rs *releaseServer) publish(t *testing.T, repo, dir, name, version string) {
	t.Helper()
	p := published{name: name, version: version, tag: "v" + version}
	if dir != "" {
		p.tag = dir + "/v" + version
	}
	root := strings.TrimSuffix(p.archiveName(), ".tar.gz")
	p.data = tarball(t, root, name, stubPlugin(version))
	sum := sha256.Sum256(p.data)
	p.sums = hex.EncodeToString(sum[:]) + "  " + p.archiveName() + "\n"
	rs.mu.Lock()
	defer rs.mu.Unlock()
	rs.repos[repo] = append(rs.repos[repo], p)
}

func (rs *releaseServer) corrupt(repo, name, version string) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	for i, p := range rs.repos[repo] {
		if p.name == name && p.version == version {
			rs.repos[repo][i].sums = strings.Repeat("0", 64) + p.sums[64:]
		}
	}
}

func (rs *releaseServer) serve(w http.ResponseWriter, r *http.Request) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	base := "http://" + r.Host
	if repo, ok := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/repos/"), "/releases"); ok && strings.HasPrefix(r.URL.Path, "/repos/") {
		type asset struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		}
		var out []map[string]any
		for i, p := range rs.repos[repo] {
			prefix := fmt.Sprintf("%s/dl/%d/", base, i)
			out = append(out, map[string]any{
				"tag_name": p.tag,
				"assets": []asset{
					{Name: p.archiveName(), URL: prefix + repo + "/" + p.archiveName()},
					{Name: "checksums.txt", URL: prefix + repo + "/checksums.txt"},
				},
			})
		}
		_ = json.NewEncoder(w).Encode(out)
		return
	}
	var index int
	var rest string
	if _, err := fmt.Sscanf(strings.TrimPrefix(r.URL.Path, "/dl/"), "%d/", &index); err != nil {
		http.NotFound(w, r)
		return
	}
	rest = strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/dl/"), fmt.Sprintf("%d/", index))
	for repo, ps := range rs.repos {
		if !strings.HasPrefix(rest, repo+"/") || index >= len(ps) {
			continue
		}
		p, file := ps[index], strings.TrimPrefix(rest, repo+"/")
		switch file {
		case "checksums.txt":
			fmt.Fprint(w, p.sums)
		case p.archiveName():
			rs.downloads.Add(1)
			if rs.holding.Load() {
				w.WriteHeader(http.StatusOK)
				w.(http.Flusher).Flush()
				rs.mu.Unlock()
				select {
				case <-rs.release:
				case <-r.Context().Done():
				}
				rs.mu.Lock()
				return
			}
			_, _ = w.Write(p.data)
		default:
			continue
		}
		return
	}
	http.NotFound(w, r)
}

func (s *sandbox) pluginsCommand(rs *releaseServer, args ...string) *exec.Cmd {
	cmd := s.command(args...)
	cmd.Env = append(cmd.Env, "BLANC_API_URL="+rs.URL, "NO_COLOR=1")
	return cmd
}

func (s *sandbox) runPlugins(rs *releaseServer, args ...string) (string, string, int) {
	s.t.Helper()
	cmd := s.pluginsCommand(rs, args...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	code := 0
	if exit, ok := err.(*exec.ExitError); ok {
		code = exit.ExitCode()
	} else if err != nil {
		s.t.Fatal(err)
	}
	return out.String(), errb.String(), code
}

func (s *sandbox) programPath(name string) string {
	return filepath.Join(s.home, ".local", "bin", "blanc-plugin-"+name)
}

func (s *sandbox) userConfigText() string {
	data, _ := os.ReadFile(filepath.Join(s.home, "config", "blanc", "config.toml"))
	return string(data)
}

func (s *sandbox) installedStub(name, version string) {
	s.t.Helper()
	if err := os.MkdirAll(filepath.Dir(s.programPath(name)), 0o755); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(s.programPath(name), []byte(stubPlugin(version)), 0o755); err != nil {
		s.t.Fatal(err)
	}
}

func TestPluginsInstall_ListInstallUpdateAndUseThePlugin(t *testing.T) {
	s := newSandbox(t)
	rs := newReleaseServer(t, "0.1.0", "0.2.0")

	out, errOut, code := s.runPlugins(rs, "plugins")
	if code != 0 || out != "claude\t\t0.2.0\tfalse\tnot installed\tzion-off/blanc\n" || errOut != "" {
		t.Fatalf("list: code %d stdout %q stderr %q", code, out, errOut)
	}

	out, errOut, code = s.runPlugins(rs, "plugins", "install", "claude")
	if code != 0 || out != "claude\n" || !strings.Contains(errOut, "is not on your PATH") {
		t.Fatalf("install: code %d stdout %q stderr %q", code, out, errOut)
	}
	info, err := os.Stat(s.programPath("claude"))
	if err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("program: %v, %v", info, err)
	}
	if got := s.userConfigText(); got != "plugins = [\"claude\"]\n" {
		t.Fatalf("install did not enable the plugin: config = %q", got)
	}

	out, _, code = s.runPlugins(rs, "plugins")
	if code != 0 || out != "claude\t0.2.0\t0.2.0\ttrue\tup to date\tzion-off/blanc\n" {
		t.Fatalf("list after install: code %d stdout %q", code, out)
	}

	before := rs.downloads.Load()
	out, _, code = s.runPlugins(rs, "plugins", "install", "claude", "--json")
	if code != 0 || !strings.Contains(out, `"action":"unchanged"`) || !strings.Contains(out, `"enabled":true,"newly_enabled":false`) || rs.downloads.Load() != before {
		t.Fatalf("second install: code %d stdout %q downloads %d -> %d", code, out, before, rs.downloads.Load())
	}

	out, _, code = s.runPlugins(rs, "plugins", "install", "claude@v0.1.0", "--json")
	if code != 0 || !strings.Contains(out, `"action":"updated"`) || !strings.Contains(out, `"previous":"0.2.0"`) || !strings.Contains(out, `"version":"0.1.0"`) {
		t.Fatalf("downgrade: code %d stdout %q", code, out)
	}
	if got, _ := os.ReadFile(s.programPath("claude")); string(got) != stubPlugin("0.1.0") {
		t.Errorf("program after the downgrade = %q", got)
	}

	out, _, code = s.runPlugins(rs, "plugins", "update")
	if code != 0 || out != "claude\n" {
		t.Fatalf("update: code %d stdout %q", code, out)
	}
	out, _, code = s.runPlugins(rs, "plugins", "update", "--json")
	if code != 0 || !strings.Contains(out, `"action":"reinstalled"`) {
		t.Fatalf("second update: code %d stdout %q", code, out)
	}

	cmd := s.pluginsCommand(rs, "config", "show", "--json")
	cmd.Env = append(cmd.Env, "PATH="+filepath.Dir(s.programPath("claude"))+string(os.PathListSeparator)+os.Getenv("PATH"))
	shown, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(shown), `"version":"0.2.0"`) {
		t.Errorf("config show does not report the installed plugin: %s", shown)
	}

	if out, _, code := s.runPlugins(rs, "plugins", "disable", "claude"); code != 0 || out != "claude\n" {
		t.Fatalf("disable: code %d stdout %q", code, out)
	}
	if got := s.userConfigText(); got != "plugins = []\n" {
		t.Errorf("disable left config = %q", got)
	}

	log, err := os.ReadFile(filepath.Join(s.home, "state", "blanc", "blanc.log"))
	if err != nil || !strings.Contains(string(log), "plugin installed") || !strings.Contains(string(log), "plugin=claude") {
		t.Errorf("log lacks the install: %v\n%s", err, log)
	}
}

func TestPluginsInstall_UpdateReplacesAnOlderOrLocalProgram(t *testing.T) {
	s := newSandbox(t)
	rs := newReleaseServer(t, "0.2.0")
	s.installedStub("claude", "0.1.0")

	out, _, code := s.runPlugins(rs, "plugins")
	if code != 0 || out != "claude\t0.1.0\t0.2.0\tfalse\tupdate available\tzion-off/blanc\n" {
		t.Fatalf("list: code %d stdout %q", code, out)
	}
	s.installedStub("claude", "dev")
	out, _, code = s.runPlugins(rs, "plugins")
	if code != 0 || out != "claude\tdev\t0.2.0\tfalse\tunknown version\tzion-off/blanc\n" {
		t.Fatalf("list of a local build: code %d stdout %q", code, out)
	}
	out, _, code = s.runPlugins(rs, "plugins", "update")
	if code != 0 || out != "claude\n" {
		t.Fatalf("update: code %d stdout %q", code, out)
	}
	if got, _ := os.ReadFile(s.programPath("claude")); string(got) != stubPlugin("0.2.0") {
		t.Errorf("program = %q", got)
	}
	if got := s.userConfigText(); got != "" {
		t.Errorf("update touched the config: %q", got)
	}
}

func TestPluginsInstall_ABadChecksumLeavesTheInstalledProgramAlone(t *testing.T) {
	s := newSandbox(t)
	rs := newReleaseServer(t, "0.2.0")
	rs.corrupt("zion-off/blanc", "claude", "0.2.0")
	s.installedStub("claude", "0.1.0")

	out, errOut, code := s.runPlugins(rs, "plugins", "update")
	if code != 1 || out != "" || !strings.Contains(errOut, "blanc: install claude 0.2.0: the checksum of blanc-plugin-claude_0.2.0_") {
		t.Fatalf("code %d stdout %q stderr %q", code, out, errOut)
	}
	if got, _ := os.ReadFile(s.programPath("claude")); string(got) != stubPlugin("0.1.0") {
		t.Errorf("program changed to %q", got)
	}
	if entries, _ := os.ReadDir(filepath.Dir(s.programPath("claude"))); len(entries) != 1 {
		t.Errorf("bin directory holds %d entries, want 1", len(entries))
	}
}

func TestPluginsInstall_FromAnotherRepositoryAndItsFolder(t *testing.T) {
	s := newSandbox(t)
	rs := newReleaseServer(t, "0.2.0")
	rs.publish(t, acmeRepo, "tools/acme", "acme", "0.3.0")
	rs.publish(t, acmeRepo, "tools/acme", "acme", "0.4.0")
	rs.publish(t, acmeRepo, "tools/beta", "beta", "1.0.0")

	_, errOut, code := s.runPlugins(rs, "plugins", "install", acmeRepo+"/tools/acme")
	if code != 2 || !strings.Contains(errOut, "refusing to install plugins from "+acmeRepo+" without --yes") {
		t.Fatalf("without --yes: code %d stderr %q", code, errOut)
	}
	if _, err := os.Stat(s.programPath("acme")); !os.IsNotExist(err) || s.userConfigText() != "" {
		t.Fatalf("something was installed without consent: %v, config %q", err, s.userConfigText())
	}

	_, errOut, code = s.runPlugins(rs, "plugins", "install", acmeRepo, "--yes")
	if code != 2 || !strings.Contains(errOut, "publishes several plugins (acme in tools/acme, beta in tools/beta)") {
		t.Fatalf("ambiguous repository: code %d stderr %q", code, errOut)
	}

	out, _, code := s.runPlugins(rs, "plugins", "install", acmeRepo+"/tools/acme@v0.3.0", "--yes")
	if code != 0 || out != "acme\n" {
		t.Fatalf("install: code %d stdout %q", code, out)
	}
	sources, err := os.ReadFile(filepath.Join(s.home, "state", "blanc", "plugin-sources.json"))
	if err != nil || !strings.Contains(string(sources), `"acme": "`+acmeRepo+`"`) {
		t.Fatalf("sources = %q, %v", sources, err)
	}

	out, _, code = s.runPlugins(rs, "plugins")
	if code != 0 || !strings.Contains(out, "acme\t0.3.0\t0.4.0\ttrue\tupdate available\t"+acmeRepo+"\n") || !strings.Contains(out, "claude\t\t0.2.0\tfalse\tnot installed\tzion-off/blanc\n") {
		t.Fatalf("list: code %d stdout %q", code, out)
	}

	out, _, code = s.runPlugins(rs, "plugins", "update")
	if code != 0 || out != "acme\n" {
		t.Fatalf("update: code %d stdout %q", code, out)
	}
	if got, _ := os.ReadFile(s.programPath("acme")); string(got) != stubPlugin("0.4.0") {
		t.Errorf("program = %q", got)
	}

	rs.publish(t, "zion-off/blanc", "plugins/acme", "acme", "9.0.0")
	_, errOut, code = s.runPlugins(rs, "plugins", "install", "acme")
	if code != 1 || !strings.Contains(errOut, "plugin 'acme' is installed from "+acmeRepo+"; pass --replace") {
		t.Fatalf("install from the other source: code %d stderr %q", code, errOut)
	}
	if out, _, code := s.runPlugins(rs, "plugins", "install", "acme", "--replace"); code != 0 || out != "acme\n" {
		t.Fatalf("--replace: code %d stdout %q", code, out)
	}
	if got, _ := os.ReadFile(s.programPath("acme")); string(got) != stubPlugin("9.0.0") {
		t.Errorf("program after --replace = %q", got)
	}
	if sources, _ := os.ReadFile(filepath.Join(s.home, "state", "blanc", "plugin-sources.json")); strings.Contains(string(sources), "acme") {
		t.Errorf("sources still name acme: %q", sources)
	}
}

func TestPluginsInstall_CtrlCStopsTheDownloadWithStatus130(t *testing.T) {
	s := newSandbox(t)
	rs := newReleaseServer(t, "0.2.0")
	rs.holding.Store(true)

	cmd := s.pluginsCommand(rs, "plugins", "install", "claude")
	var errb bytes.Buffer
	cmd.Stderr = &errb
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for rs.downloads.Load() == 0 {
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			t.Fatal("the download never started")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := cmd.Process.Signal(syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	err := cmd.Wait()
	exit, ok := err.(*exec.ExitError)
	if !ok || exit.ExitCode() != 130 {
		t.Fatalf("exit = %v, want status 130\nstderr: %s", err, errb.String())
	}
	if _, err := os.Stat(s.programPath("claude")); !os.IsNotExist(err) {
		t.Errorf("a program was installed: %v", err)
	}
	if entries, _ := os.ReadDir(filepath.Dir(s.programPath("claude"))); len(entries) != 0 {
		t.Errorf("bin directory holds %d entries, want none", len(entries))
	}
	if got := s.userConfigText(); got != "" {
		t.Errorf("config = %q, want untouched", got)
	}
}

func TestPluginsInstall_UnreachableGitHubFailsWithOneLine(t *testing.T) {
	s := newSandbox(t)
	rs := newReleaseServer(t)
	rs.Server.CloseClientConnections()
	rs.Close()
	_, errOut, code := s.runPlugins(rs, "plugins")
	if code != 1 || !strings.HasPrefix(errOut, "blanc: zion-off/blanc: read the release list: ") || strings.Count(errOut, "\n") != 1 {
		t.Fatalf("code %d stderr %q", code, errOut)
	}
}
