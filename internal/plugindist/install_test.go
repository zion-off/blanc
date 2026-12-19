package plugindist

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func buildArchive(t *testing.T, root string, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: root + "/", Typeflag: tar.TypeDir, Mode: 0o755}); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		mode := int64(0o644)
		if strings.HasPrefix(name, "blanc-plugin-") {
			mode = 0o755
		}
		if err := tw.WriteHeader(&tar.Header{Name: root + "/" + name, Typeflag: tar.TypeReg, Mode: mode, Size: int64(len(content))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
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

func pluginArchive(t *testing.T, name, version, goos, goarch, program string) (string, []byte) {
	t.Helper()
	root := fmt.Sprintf("blanc-plugin-%s_%s_%s_%s", name, version, goos, goarch)
	data := buildArchive(t, root, map[string]string{"README.md": "readme", "blanc-plugin-" + name: program})
	return root + ".tar.gz", data
}

func (f *fakeGitHub) corruptChecksum(tag, archive string) {
	for _, releases := range f.releases {
		for i := range releases {
			if releases[i].tag == tag {
				releases[i].sums[archive] = strings.Repeat("0", 64)
			}
		}
	}
}

func (f *fakeGitHub) installer() *Installer {
	return NewInstaller(NewDownloader(f.endpoint(), quietLog()), quietLog())
}

func (f *fakeGitHub) catalog(t *testing.T) []Plugin {
	t.Helper()
	list, err := f.releaseClient().Releases(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return Catalog(list.Releases, "linux", "amd64")
}

func stubProgram(version string) string {
	return "#!/bin/sh\nprintf '{\"protocol_version\":1,\"version\":\"" + version + "\"}'\n"
}

func publishClaude(t *testing.T, f *fakeGitHub, versions ...string) {
	t.Helper()
	for _, version := range versions {
		archives := map[string][]byte{}
		for _, platform := range [][2]string{{"linux", "amd64"}, {"darwin", "arm64"}} {
			name, data := pluginArchive(t, "claude", version, platform[0], platform[1], stubProgram(version))
			archives[name] = data
		}
		f.publish("plugins/claude-code/v"+version, archives)
	}
}

func latestClaude(t *testing.T, f *fakeGitHub) Plugin {
	t.Helper()
	for _, p := range f.catalog(t) {
		if p.Name == "claude" {
			return p
		}
	}
	t.Fatal("claude is not in the catalog")
	return Plugin{}
}

func TestInstaller_InstallsAnExecutableProgram(t *testing.T) {
	f := newFakeGitHub(t)
	publishClaude(t, f, "0.1.0")
	dir := filepath.Join(t.TempDir(), "nested", "bin")

	path, err := f.installer().Install(context.Background(), latestClaude(t, f), dir)
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(dir, "blanc-plugin-claude") {
		t.Errorf("path = %s", path)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("stat = %v, %v", info, err)
	}
	if got, _ := os.ReadFile(path); string(got) != stubProgram("0.1.0") {
		t.Errorf("content = %q", got)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("directory holds %d entries, want only the program", len(entries))
	}
}

func TestInstaller_ReplacesAnInstalledProgram(t *testing.T) {
	f := newFakeGitHub(t)
	publishClaude(t, f, "0.2.0")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "blanc-plugin-claude"), []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := f.installer().Install(context.Background(), latestClaude(t, f), dir); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "blanc-plugin-claude")); string(got) != stubProgram("0.2.0") {
		t.Errorf("content = %q", got)
	}
}

func TestInstaller_ChecksumMismatchChangesNothing(t *testing.T) {
	f := newFakeGitHub(t)
	publishClaude(t, f, "0.1.0")
	p := latestClaude(t, f)
	f.corruptChecksum("plugins/claude-code/v0.1.0", p.ArchiveName)
	dir := t.TempDir()
	existing := filepath.Join(dir, "blanc-plugin-claude")
	if err := os.WriteFile(existing, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}

	_, err := f.installer().Install(context.Background(), p, dir)
	if err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("err = %v, want a checksum error", err)
	}
	if got, _ := os.ReadFile(existing); string(got) != "old" {
		t.Errorf("existing program changed to %q", got)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("directory holds %d entries, want 1", len(entries))
	}
}

func TestInstaller_ArchiveWithoutTheProgramFails(t *testing.T) {
	f := newFakeGitHub(t)
	root := "blanc-plugin-claude_0.1.0_linux_amd64"
	data := buildArchive(t, root, map[string]string{"README.md": "only a readme"})
	f.publish("plugins/claude-code/v0.1.0", map[string][]byte{root + ".tar.gz": data})
	dir := t.TempDir()

	_, err := f.installer().Install(context.Background(), latestClaude(t, f), dir)
	if !errors.Is(err, errMemberMissing) {
		t.Fatalf("err = %v, want errMemberMissing", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("directory holds %d entries, want none", len(entries))
	}
}

func TestInstaller_NeverWritesOutsideTheTargetDirectory(t *testing.T) {
	f := newFakeGitHub(t)
	data := buildArchive(t, "../../escape", map[string]string{"blanc-plugin-claude": "program"})
	f.publish("plugins/claude-code/v0.1.0", map[string][]byte{"blanc-plugin-claude_0.1.0_linux_amd64.tar.gz": data})
	parent := t.TempDir()
	dir := filepath.Join(parent, "bin")

	if _, err := f.installer().Install(context.Background(), latestClaude(t, f), dir); err != nil {
		t.Fatal(err)
	}
	var found []string
	_ = filepath.WalkDir(parent, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			found = append(found, path)
		}
		return nil
	})
	if want := []string{filepath.Join(dir, "blanc-plugin-claude")}; !slices.Equal(found, want) {
		t.Errorf("files = %v, want %v", found, want)
	}
}

func TestInstaller_CancellationStopsTheInstall(t *testing.T) {
	f := newFakeGitHub(t)
	publishClaude(t, f, "0.1.0")
	p := latestClaude(t, f)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	dir := t.TempDir()
	if _, err := f.installer().Install(ctx, p, dir); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("directory holds %d entries, want none", len(entries))
	}
}

func TestInstaller_InstallsFromAPrivateRepositoryWithAToken(t *testing.T) {
	const repo = "acme/private-plugin"
	f := newFakeGitHub(t)
	name, data := pluginArchive(t, "claude", "0.1.0", "linux", "amd64", stubProgram("0.1.0"))
	f.publishIn(repo, "v0.1.0", map[string][]byte{name: data})
	f.private[repo] = true
	endpoint := f.endpoint().WithRepo(repo)

	if _, err := NewReleaseClient(endpoint, quietLog()).Releases(context.Background()); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("without a token err = %v, want a 404", err)
	}

	endpoint.Fallback = func(context.Context) string { return "from-gh" }
	list, err := NewReleaseClient(endpoint, quietLog()).Releases(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	catalog := Catalog(list.Releases, "linux", "amd64")
	if len(catalog) != 1 {
		t.Fatalf("catalog = %v", catalog)
	}
	installer := NewInstaller(NewDownloader(endpoint, quietLog()), quietLog())
	path, err := installer.Install(context.Background(), catalog[0], t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode()&0o111 == 0 {
		t.Fatalf("installed program = %v, %v", info, err)
	}
}
