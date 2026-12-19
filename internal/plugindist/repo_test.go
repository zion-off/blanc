package plugindist

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func (f *fakeGitHub) sources() SourceFactory {
	return func(repo string) ReleaseSource { return NewReleaseClient(f.endpoint().WithRepo(repo), quietLog()) }
}

func (f *fakeGitHub) repo(t *testing.T) *Repo {
	t.Helper()
	origins := NewOrigins(filepath.Join(t.TempDir(), "state", "plugin-sources.json"))
	return newRepo(f.sources(), f.installer(), origins, quietLog(), "linux", "amd64")
}

func TestRepo_EntriesCarryEveryReleaseAndTheInstalledVersion(t *testing.T) {
	f := newFakeGitHub(t)
	publishClaude(t, f, "0.1.0", "0.2.0")
	repo := f.repo(t)
	dir := t.TempDir()

	listing, err := repo.Entries(context.Background(), "", dir)
	if err != nil || len(listing.Entries) != 1 || listing.Truncated {
		t.Fatalf("listing = %+v, %v", listing, err)
	}
	e := listing.Entries[0]
	if e.Version != "0.2.0" || !slices.Equal(e.Versions(), []string{"0.2.0", "0.1.0"}) || e.Status() != StatusNotInstalled {
		t.Errorf("entry = %+v, status %q", e, e.Status())
	}
	if old, ok := e.Release("0.1.0"); !ok || old.Version != "0.1.0" {
		t.Errorf("Release(0.1.0) = %+v, %v", old, ok)
	}
	if _, ok := e.Release("9.9.9"); ok {
		t.Error("Release(9.9.9) found something")
	}

	if err := os.WriteFile(filepath.Join(dir, "blanc-plugin-claude"), []byte(stubProgram("0.1.0")), 0o755); err != nil {
		t.Fatal(err)
	}
	listing, _ = repo.Entries(context.Background(), "", dir)
	if e := listing.Entries[0]; e.Status() != StatusOutdated || e.InstalledVersion != "0.1.0" {
		t.Errorf("entry = %+v status %q", e, e.Status())
	}

	if _, err := repo.Install(context.Background(), listing.Entries[0].Plugin, dir); err != nil {
		t.Fatal(err)
	}
	listing, _ = repo.Entries(context.Background(), "", dir)
	if listing.Entries[0].Status() != StatusCurrent {
		t.Errorf("status after install = %q", listing.Entries[0].Status())
	}
}

func TestRepo_NoBuildForThePlatformIsAnError(t *testing.T) {
	f := newFakeGitHub(t)
	publishClaude(t, f, "0.1.0")
	repo := newRepo(f.sources(), f.installer(), NewOrigins(filepath.Join(t.TempDir(), "o.json")), quietLog(), "plan9", "386")
	if _, err := repo.Entries(context.Background(), "", t.TempDir()); err == nil || !strings.Contains(err.Error(), "plan9 386") {
		t.Fatalf("err = %v", err)
	}
}

func TestRepo_EntriesOfAnotherRepository(t *testing.T) {
	f := newFakeGitHub(t)
	publishClaude(t, f, "0.1.0")
	name, data := pluginArchive(t, "acme", "0.3.0", "linux", "amd64", stubProgram("0.3.0"))
	f.publishIn("zion-off/blanc-plugin-acme", "tools/acme/v0.3.0", map[string][]byte{name: data})
	repo := f.repo(t)

	listing, err := repo.Entries(context.Background(), "zion-off/blanc-plugin-acme", t.TempDir())
	if err != nil || len(listing.Entries) != 1 {
		t.Fatalf("listing = %+v, %v", listing, err)
	}
	if e := listing.Entries[0]; e.Name != "acme" || e.Dir != "tools/acme" || e.Source != "zion-off/blanc-plugin-acme" {
		t.Errorf("entry = %+v", e)
	}
	if _, err := repo.Entries(context.Background(), "someone/empty", t.TempDir()); err == nil || !strings.Contains(err.Error(), "someone/empty publishes no plugin") {
		t.Errorf("err = %v", err)
	}
}
