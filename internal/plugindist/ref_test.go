package plugindist

import (
	"testing"
)

func TestParseRef(t *testing.T) {
	cases := []struct {
		in   string
		want Ref
	}{
		{"claude", Ref{Name: "claude"}},
		{"claude@latest", Ref{Name: "claude"}},
		{"claude@0.1.0", Ref{Name: "claude", Version: "0.1.0"}},
		{"claude@v0.1.0", Ref{Name: "claude", Version: "0.1.0"}},
		{"zion-off/blanc-plugin-acme", Ref{Repo: "zion-off/blanc-plugin-acme"}},
		{"zion-off/blanc-plugin-acme@v1.2.3", Ref{Repo: "zion-off/blanc-plugin-acme", Version: "1.2.3"}},
		{"zion-off/mono/tools/acme@1.0.0", Ref{Repo: "zion-off/mono", Folder: "tools/acme", Version: "1.0.0"}},
		{"github.com/zion-off/mono/acme", Ref{Repo: "zion-off/mono", Folder: "acme"}},
		{"https://github.com/zion-off/mono", Ref{Repo: "zion-off/mono"}},
		{"zion-off/blanc/plugins/claude-code", Ref{Folder: "plugins/claude-code"}},
		{"ZION-OFF/blanc", Ref{}},
	}
	for _, c := range cases {
		got, err := ParseRef(c.in)
		if err != nil || got != c.want {
			t.Errorf("ParseRef(%q) = %+v, %v; want %+v", c.in, got, err, c.want)
		}
	}
	for _, bad := range []string{"claude@", "claude@1.0", "claude@1.0.0-rc.1", "a/", "/a", "a//b", "a/b/../c", "a/b/./c", "a/b c", "-/x/y z", "owner/repo/", "x@y/z"} {
		if got, err := ParseRef(bad); err == nil {
			t.Errorf("ParseRef(%q) = %+v, want an error", bad, got)
		}
	}
	if !(Ref{Name: "claude"}).Official() || (Ref{Repo: "o/r"}).Official() || (Ref{Folder: "x"}).Official() {
		t.Error("Official() is wrong")
	}
}
