package theme_test

import (
	"testing"

	"github.com/zion-off/blanc/internal/theme"
)

func TestParseHex(t *testing.T) {
	cases := map[string]theme.RGBA{
		"#fff":      {255, 255, 255, 255},
		"#2f6fdd":   {0x2f, 0x6f, 0xdd, 255},
		"#2F6FDD80": {0x2f, 0x6f, 0xdd, 0x80},
		" #000000 ": {0, 0, 0, 255},
	}
	for in, want := range cases {
		got, err := theme.ParseHex(in)
		if err != nil || got != want {
			t.Errorf("ParseHex(%q) = %+v, %v; want %+v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "fff", "#ff", "#ggg", "#12345", "#1234567", "rgb(1,2,3)"} {
		if _, err := theme.ParseHex(bad); err == nil {
			t.Errorf("ParseHex(%q) should fail", bad)
		}
	}
}

func TestRGBA_StringRoundTrips(t *testing.T) {
	for _, in := range []string{"#2f6fdd", "#2f6fdd80"} {
		c, _ := theme.ParseHex(in)
		if c.String() != in {
			t.Errorf("String() = %q, want %q", c.String(), in)
		}
	}
}

func TestRGBA_OverBlendsAgainstBackdrop(t *testing.T) {
	white := theme.RGBA{255, 255, 255, 255}
	black := theme.RGBA{0, 0, 0, 255}
	half := theme.RGBA{255, 255, 255, 128}
	if got := half.Over(black); got.A != 255 || got.R < 127 || got.R > 129 {
		t.Errorf("half white over black = %+v", got)
	}
	if got := white.Over(black); got != white {
		t.Errorf("opaque colour must be unchanged, got %+v", got)
	}
}

func TestTokens(t *testing.T) {
	if len(theme.Tokens()) != 17 || !theme.IsToken("accent_text") || theme.IsToken("purple") {
		t.Errorf("tokens = %v", theme.Tokens())
	}
	got := theme.Tokens()
	got[0] = "mutated"
	if theme.Tokens()[0] == "mutated" {
		t.Error("Tokens must return a copy")
	}
}
