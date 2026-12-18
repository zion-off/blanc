package theme_test

import (
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/theme"
)

func resolved(t *testing.T, v theme.Variant, overrides map[string]string) theme.Resolved {
	t.Helper()
	r, err := theme.Resolve(v, overrides)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestDefaultsCoverEveryTokenInBothVariants(t *testing.T) {
	for _, v := range []theme.Variant{theme.Dark, theme.Light} {
		d := theme.Defaults(v)
		for _, token := range theme.Tokens() {
			value, ok := d[token]
			if !ok {
				t.Errorf("%s: no default for token %q", v, token)
				continue
			}
			if _, err := theme.ParseHex(value); err != nil {
				t.Errorf("%s.%s: %v", v, token, err)
			}
		}
		if len(d) != len(theme.Tokens()) {
			t.Errorf("%s: %d defaults for %d tokens", v, len(d), len(theme.Tokens()))
		}
	}
}

func TestResolveAppliesAlphaAgainstTheRightBackdrop(t *testing.T) {
	r := resolved(t, theme.Dark, nil)
	if r.Line.A != 255 || r.Hover.A != 255 || r.Fill.A != 255 {
		t.Fatalf("resolved colours must be opaque: %+v", r)
	}
	if r.Line == r.LineOnBg || r.Hover == r.HoverOnBg || r.Fill == r.FillOnCard {
		t.Error("the same translucent token must resolve differently over bg and card")
	}
	if r.Hover.R <= r.Card.R {
		t.Errorf("dark hover must be lighter than the card: %v vs %v", r.Hover, r.Card)
	}
	light := resolved(t, theme.Light, nil)
	if light.Hover.R >= light.Card.R {
		t.Errorf("light hover must be darker than the card: %v vs %v", light.Hover, light.Card)
	}
}

func TestResolveOverrides(t *testing.T) {
	r := resolved(t, theme.Dark, map[string]string{"accent": "#ff0000", "card": "#101010"})
	if r.Accent != (theme.RGBA{255, 0, 0, 255}) || r.Card != (theme.RGBA{16, 16, 16, 255}) {
		t.Errorf("overrides not applied: accent=%v card=%v", r.Accent, r.Card)
	}
	if r.Text != resolved(t, theme.Dark, nil).Text {
		t.Error("tokens without an override keep their default")
	}
	if r.Hover == resolved(t, theme.Dark, nil).Hover {
		t.Error("translucent tokens must resolve against the overridden card")
	}
	if _, err := theme.Resolve(theme.Dark, map[string]string{"nope": "#000000"}); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Errorf("unknown token: %v", err)
	}
	if _, err := theme.Resolve(theme.Light, map[string]string{"text": "red"}); err == nil || !strings.Contains(err.Error(), "text") {
		t.Errorf("bad hex: %v", err)
	}
}

type surfaceCase struct {
	name string
	fg   func(theme.Resolved) theme.RGBA
}

func TestDefaultPalettesMeetTextContrastOnEverySurface(t *testing.T) {
	surfaces := map[string]func(theme.Resolved) theme.RGBA{
		"bg":           func(r theme.Resolved) theme.RGBA { return r.Bg },
		"card":         func(r theme.Resolved) theme.RGBA { return r.Card },
		"sel_inactive": func(r theme.Resolved) theme.RGBA { return r.SelInactive },
		"hover":        func(r theme.Resolved) theme.RGBA { return r.Hover },
		"fill on bg":   func(r theme.Resolved) theme.RGBA { return r.Fill },
	}
	texts := map[string]func(theme.Resolved) theme.RGBA{
		"text": func(r theme.Resolved) theme.RGBA { return r.Text }, "dim": func(r theme.Resolved) theme.RGBA { return r.Dim },
		"accent_text": func(r theme.Resolved) theme.RGBA { return r.AccentText }, "open": func(r theme.Resolved) theme.RGBA { return r.Open },
		"prog": func(r theme.Resolved) theme.RGBA { return r.Prog }, "review": func(r theme.Resolved) theme.RGBA { return r.Review },
		"blocked": func(r theme.Resolved) theme.RGBA { return r.Blocked }, "closed": func(r theme.Resolved) theme.RGBA { return r.Closed },
	}
	for _, v := range []theme.Variant{theme.Dark, theme.Light} {
		r := resolved(t, v, nil)
		for sName, surface := range surfaces {
			for tName, text := range texts {
				if got := theme.Contrast(text(r), surface(r)); got < 4.5 {
					t.Errorf("%s: %s on %s = %.2f:1, want at least 4.5:1", v, tName, sName, got)
				}
			}
		}
		if got := theme.Contrast(r.OnAccent, r.Accent); got < 4.5 {
			t.Errorf("%s: white on accent = %.2f:1", v, got)
		}
	}
}

func TestDegradeTrueColorIsIdentity(t *testing.T) {
	r := resolved(t, theme.Dark, nil)
	if theme.Degrade(r, theme.TrueColor) != r {
		t.Error("truecolor must not change anything")
	}
}

func TestDegrade256SnapsToThePaletteAndKeepsSurfacesApart(t *testing.T) {
	for _, v := range []theme.Variant{theme.Dark, theme.Light} {
		d := theme.Degrade(resolved(t, v, nil), theme.Color256)
		for name, pair := range map[string][2]theme.RGBA{
			"card vs bg": {d.Card, d.Bg}, "hover vs card": {d.Hover, d.Card}, "sel_inactive vs card": {d.SelInactive, d.Card},
			"sel_inactive vs hover": {d.SelInactive, d.Hover}, "fill vs bg": {d.Fill, d.Bg}, "accent vs text": {d.Accent, d.Text},
		} {
			if pair[0] == pair[1] {
				t.Errorf("%s/256: %s collapsed to %v", v, name, pair[0])
			}
		}
		if theme.Contrast(d.Text, d.Card) < 7 || theme.Contrast(d.Text, d.SelInactive) < 4.5 {
			t.Errorf("%s/256: text lost contrast", v)
		}
	}
}

func TestDegrade16UsesOnlyAnsiColours(t *testing.T) {
	ansi := map[theme.RGBA]bool{}
	for _, c := range []theme.RGBA{
		{0, 0, 0, 255}, {205, 0, 0, 255}, {0, 205, 0, 255}, {205, 205, 0, 255}, {0, 0, 238, 255}, {205, 0, 205, 255},
		{0, 205, 205, 255}, {229, 229, 229, 255}, {127, 127, 127, 255}, {255, 0, 0, 255}, {0, 255, 0, 255},
		{255, 255, 0, 255}, {92, 92, 255, 255}, {255, 0, 255, 255}, {0, 255, 255, 255}, {255, 255, 255, 255},
	} {
		ansi[c] = true
	}
	for _, v := range []theme.Variant{theme.Dark, theme.Light} {
		d := theme.Degrade(resolved(t, v, nil), theme.Color16)
		for name, c := range map[string]theme.RGBA{"bg": d.Bg, "text": d.Text, "accent": d.Accent, "prog": d.Prog, "closed": d.Closed, "sel": d.SelInactive} {
			if !ansi[c] {
				t.Errorf("%s/16: %s = %v is not one of the 16 ANSI colours", v, name, c)
			}
		}
		if d.Text == d.Bg || d.SelInactive == d.Text || d.Accent == d.Text {
			t.Errorf("%s/16: text must stay readable: %+v", v, d)
		}
	}
	dark, light := theme.Degrade(resolved(t, theme.Dark, nil), theme.Color16), theme.Degrade(resolved(t, theme.Light, nil), theme.Color16)
	if dark.Bg == light.Bg {
		t.Error("light and dark must stay different in 16 colours")
	}
}
