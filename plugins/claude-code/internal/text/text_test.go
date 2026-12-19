package text_test

import (
	"testing"

	"github.com/zion-off/blanc/plugins/claude-code/internal/text"
)

func TestOneLine(t *testing.T) {
	tests := []struct {
		name, in string
		limit    int
		want     string
	}{
		{"collapses breaks and runs of space", "a\n\n b\t c  ", 0, "a b c"},
		{"cuts to the limit with an ellipsis", "abcdefghij", 5, "abcd…"},
		{"counts runes, not bytes", "ééééé", 5, "ééééé"},
		{"leaves a short line alone", "abc", 5, "abc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := text.OneLine(tt.in, tt.limit); got != tt.want {
				t.Errorf("OneLine() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTruncate_KeepsLineBreaks(t *testing.T) {
	if got := text.Truncate("a\nb\ncdef", 6); got != "a\nb\nc…" {
		t.Errorf("Truncate() = %q", got)
	}
}

func TestShortenHome(t *testing.T) {
	tests := []struct{ path, home, want string }{
		{"/home/me/work", "/home/me", "~/work"},
		{"/home/me", "/home/me", "~"},
		{"/home/meow/work", "/home/me", "/home/meow/work"},
		{"/srv", "", "/srv"},
	}
	for _, tt := range tests {
		if got := text.ShortenHome(tt.path, tt.home); got != tt.want {
			t.Errorf("ShortenHome(%q, %q) = %q, want %q", tt.path, tt.home, got, tt.want)
		}
	}
}

func TestExpandHome(t *testing.T) {
	tests := []struct{ path, home, want string }{
		{"~/work", "/home/me", "/home/me/work"},
		{"~", "/home/me", "/home/me"},
		{"~other/work", "/home/me", "~other/work"},
		{"/srv", "/home/me", "/srv"},
		{"~/work", "", "~/work"},
	}
	for _, tt := range tests {
		if got := text.ExpandHome(tt.path, tt.home); got != tt.want {
			t.Errorf("ExpandHome(%q, %q) = %q, want %q", tt.path, tt.home, got, tt.want)
		}
	}
}
