package plugindist

import (
	"fmt"
	"slices"
	"testing"
)

func names(plugins []Plugin) []string {
	out := make([]string, len(plugins))
	for i, p := range plugins {
		out[i] = p.Name + "@" + p.Version
	}
	return out
}

func TestCatalog_ListsEveryStableReleaseNewestFirst(t *testing.T) {
	asset := func(name, version string) []Asset {
		base := "https://dl/" + name + "/" + version + "/"
		return []Asset{
			{Name: "blanc-plugin-" + name + "_" + version + "_linux_amd64.tar.gz", URL: base + "a"},
			{Name: "blanc-plugin-" + name + "_" + version + "_darwin_arm64.tar.gz", URL: base + "b"},
			{Name: "checksums.txt", URL: base + "sums"},
		}
	}
	releases := []Release{
		{Tag: "v0.2.0", Assets: []Asset{{Name: "blanc_0.2.0_linux_amd64.tar.gz", URL: "x"}, {Name: "checksums.txt", URL: "y"}}},
		{Tag: "plugins/claude-code/v0.1.0", Assets: asset("claude", "0.1.0")},
		{Tag: "plugins/claude-code/v0.10.0", Assets: asset("claude", "0.10.0")},
		{Tag: "plugins/claude-code/v0.9.0", Assets: asset("claude", "0.9.0")},
		{Tag: "plugins/claude-code/v1.0.0-rc.1", Prerelease: true, Assets: asset("claude", "1.0.0")},
		{Tag: "plugins/claude-code/v2.0.0", Draft: true, Assets: asset("claude", "2.0.0")},
		{Tag: "plugins/other/v0.3.0", Assets: asset("other", "0.3.0")},
		{Tag: "plugins/nosums/v0.3.0", Assets: asset("nosums", "0.3.0")[:2]},
		{Tag: "plugins/mismatch/v0.3.0", Assets: asset("mismatch", "0.4.0")},
	}

	got := Catalog(releases, "linux", "amd64")
	want := []string{"claude@0.10.0", "claude@0.9.0", "claude@0.1.0", "other@0.3.0"}
	if !slices.Equal(names(got), want) {
		t.Fatalf("catalog = %v, want %v", names(got), want)
	}
	if got[0].Archive != "https://dl/claude/0.10.0/a" || got[0].Checksums != "https://dl/claude/0.10.0/sums" || got[0].ArchiveName != "blanc-plugin-claude_0.10.0_linux_amd64.tar.gz" {
		t.Errorf("claude = %+v", got[0])
	}
	if got := Catalog(releases, "windows", "amd64"); len(got) != 0 {
		t.Errorf("windows catalog = %v, want none", names(got))
	}
}

func TestNormalizeVersion(t *testing.T) {
	for in, want := range map[string]string{"0.1.0": "0.1.0", "v0.1.0": "0.1.0", "10.20.30": "10.20.30"} {
		if got, ok := NormalizeVersion(in); !ok || got != want {
			t.Errorf("NormalizeVersion(%q) = %q, %v", in, got, ok)
		}
	}
	for _, bad := range []string{"", "latest", "1.0", "v", "1.0.0-rc.1", "vv1.0.0", "1.0.0.0"} {
		if _, ok := NormalizeVersion(bad); ok {
			t.Errorf("NormalizeVersion(%q) accepted", bad)
		}
	}
}

func TestCatalog_ReadsTheFolderOfEachPluginFromItsTag(t *testing.T) {
	assets := func(name, version string) []Asset {
		return []Asset{
			{Name: "blanc-plugin-" + name + "_" + version + "_linux_amd64.tar.gz", URL: "https://dl/" + name + version},
			{Name: "checksums.txt", URL: "https://dl/sums" + name + version},
		}
	}
	releases := []Release{
		{Tag: "v1.0.0", Assets: assets("rootp", "1.0.0")},
		{Tag: "tools/acme/v0.3.0", Assets: assets("acme", "0.3.0")},
		{Tag: "plugins/claude-code/v0.1.0", Assets: assets("claude", "0.1.0")},
	}
	dirs := map[string]string{}
	for _, p := range Catalog(releases, "linux", "amd64") {
		dirs[p.Name] = p.Dir
	}
	want := map[string]string{"rootp": "", "acme": "tools/acme", "claude": "plugins/claude-code"}
	if fmt.Sprint(dirs) != fmt.Sprint(want) {
		t.Errorf("dirs = %v, want %v", dirs, want)
	}
}
