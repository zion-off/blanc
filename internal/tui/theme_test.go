package tui

import (
	"fmt"
	"image/color"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	tokens "github.com/zion-off/blanc/internal/theme"
)

func TestPalette_TextContrastMeetsWCAGAAInBothVariants(t *testing.T) {
	for _, mode := range []string{themeDark, themeLight} {
		th := newTheme(mode, nil, cornersRounded)
		r := th.res
		type pair struct {
			name   string
			fg, bg tokens.RGBA
		}
		var pairs []pair
		for _, surface := range []struct {
			name string
			c    tokens.RGBA
		}{{"bg", r.Bg}, {"card", r.Card}, {"sel_inactive", r.SelInactive}, {"hover", r.Hover}} {
			for _, fg := range []struct {
				name string
				c    tokens.RGBA
			}{{"text", r.Text}, {"dim", r.Dim}, {"accent_text", r.AccentText}, {"open", r.Open}, {"prog", r.Prog}, {"review", r.Review}, {"blocked", r.Blocked}, {"closed", r.Closed}} {
				if surface.name == "bg" && fg.name != "text" && fg.name != "dim" && fg.name != "accent_text" {
					continue
				}
				pairs = append(pairs, pair{fg.name + " on " + surface.name, fg.c, surface.c})
			}
		}
		pairs = append(pairs, pair{"selection text on accent", r.OnAccent, r.Accent})
		for _, p := range pairs {
			if got := tokens.Contrast(p.fg, p.bg); got < 4.5 {
				t.Errorf("%s: %s contrast %.2f is below 4.5", mode, p.name, got)
			}
		}
	}
}

func TestPalette_GlowKeepsHoveredStatusTextReadable(t *testing.T) {
	for _, mode := range []string{themeDark, themeLight} {
		th := newTheme(mode, nil, cornersRounded)
		for name, c := range map[string]tokens.RGBA{"open": th.res.Open, "prog": th.res.Prog, "closed": th.res.Closed} {
			glowed := th.glow(stdColor{c})
			if got := tokens.Contrast(rgbaOf(glowed), th.res.Hover); got < 4.5 {
				t.Errorf("%s: hovered %s contrast %.2f is below 4.5", mode, name, got)
			}
		}
	}
}

type stdColor struct{ c tokens.RGBA }

func (s stdColor) RGBA() (r, g, b, a uint32) {
	return uint32(s.c.R) * 0x101, uint32(s.c.G) * 0x101, uint32(s.c.B) * 0x101, 0xffff
}

func TestCorners_RoundedAndSquareGlyphsInChips(t *testing.T) {
	cases := []struct {
		corners  string
		chip     []string
		rejected []string
	}{
		{cornersRounded, []string{"◖", "◗"}, []string{"┌", "┐", "└", "┘"}},
		{cornersSquare, nil, []string{"╭", "╮", "╰", "╯", "◖", "◗"}},
	}
	for _, tc := range cases {
		t.Run(tc.corners, func(t *testing.T) {
			h := newHarnessWith(t, threeLists(), harnessOpts{corners: tc.corners})
			h.keys("z")
			screen := h.screen()
			for _, g := range tc.chip {
				if !strings.Contains(screen, g) {
					t.Errorf("chips lack %q", g)
				}
			}
			for _, g := range tc.rejected {
				if strings.Contains(screen, g) {
					t.Errorf("unexpected %q", g)
				}
			}
		})
	}
}

func TestDialogs_HaveNoBorder(t *testing.T) {
	for _, corners := range []string{cornersRounded, cornersSquare} {
		t.Run(corners, func(t *testing.T) {
			h := newHarnessWith(t, threeLists(), harnessOpts{corners: corners, width: 150, height: 30})
			h.keys("e")
			if !h.m.ov.modals.open() {
				t.Fatal("e must open the title dialog")
			}
			for _, g := range []string{"╭", "╮", "╰", "╯", "┌", "┐", "└", "┘", "│", "─"} {
				if strings.Contains(h.screen(), g) {
					t.Errorf("the dialog draws a border glyph %q:\n%s", g, h.screen())
				}
			}
		})
	}
}

func TestCorners_UnknownNameFallsBackToSquare(t *testing.T) {
	if name, known := normalizeCorners("hexagon"); known || name != cornersSquare {
		t.Fatalf("got %q known=%v", name, known)
	}
	if name, known := normalizeCorners("ROUND"); !known || name != cornersRounded {
		t.Fatalf("got %q known=%v", name, known)
	}
	if name, known := normalizeCorners("Square"); !known || name != cornersSquare {
		t.Fatalf("got %q known=%v", name, known)
	}
	if name, known := normalizeCorners(""); !known || name != cornersSquare {
		t.Fatalf("got %q known=%v", name, known)
	}
}

func TestCorners_ChipWidthIsTheSameInBothStyles(t *testing.T) {
	a := newHarnessWith(t, threeLists(), harnessOpts{corners: cornersRounded})
	b := newHarnessWith(t, threeLists(), harnessOpts{corners: cornersSquare})
	a.keys("z")
	b.keys("z")
	ra, rb := a.regionOf(hitTab, forList(1)), b.regionOf(hitTab, forList(1))
	if ra.w != rb.w {
		t.Fatalf("chip widths differ: rounded %d, square %d", ra.w, rb.w)
	}
}

func TestColors_OverridesReachTheFrame(t *testing.T) {
	plain := newHarnessWith(t, threeLists(), harnessOpts{})
	custom := newHarnessWith(t, threeLists(), harnessOpts{colors: map[string]map[string]string{"dark": {"sel_inactive": "#ff0000"}}})
	if strings.Contains(plain.m.frame, "48;2;255;0;0") {
		t.Fatal("precondition: default frame has no red")
	}
	if !strings.Contains(custom.m.frame, "48;2;255;0;0") {
		t.Fatalf("sel_inactive override missing from the frame")
	}
}

func TestColors_OnlyTheActiveVariantIsApplied(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{theme: themeLight, colors: map[string]map[string]string{"dark": {"accent": "#ff0000"}}})
	if strings.Contains(h.m.frame, "48;2;255;0;0") {
		t.Fatal("a dark override leaked into the light theme")
	}
}

func TestColors_InvalidOverridesWarnAndFallBack(t *testing.T) {
	th := newTheme(themeDark, map[string]map[string]string{"dark": {"accent": "not-a-colour"}}, cornersRounded)
	if len(th.warnings) == 0 {
		t.Fatal("a bad override must produce a warning")
	}
	defaults, err := tokens.Resolve(tokens.Dark, nil)
	if err != nil {
		t.Fatal(err)
	}
	if th.res.Accent != defaults.Accent {
		t.Fatalf("fell back to %v", th.res.Accent)
	}
}

func TestTheme_AutoFollowsTheTerminalBackground(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{theme: themeAuto})
	h.send(tea.BackgroundColorMsg{Color: stdColor{tokens.RGBA{R: 250, G: 250, B: 250, A: 255}}})
	if h.m.th.dark {
		t.Fatal("a light background must switch auto to light")
	}
	h.send(tea.BackgroundColorMsg{Color: stdColor{tokens.RGBA{R: 10, G: 10, B: 10, A: 255}}})
	if !h.m.th.dark {
		t.Fatal("a dark background must switch auto back to dark")
	}
}

func TestTheme_ExplicitThemeIgnoresTheTerminalBackground(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{theme: themeDark})
	h.send(tea.BackgroundColorMsg{Color: stdColor{tokens.RGBA{R: 250, G: 250, B: 250, A: 255}}})
	if !h.m.th.dark {
		t.Fatal("an explicit theme must not follow the terminal")
	}
}

func TestTheme_InitAsksForTheBackgroundOnlyInAuto(t *testing.T) {
	auto := newHarnessWith(t, threeLists(), harnessOpts{theme: themeAuto})
	fixed := newHarnessWith(t, threeLists(), harnessOpts{theme: themeLight})
	if auto.m.th.mode != themeAuto || fixed.m.th.mode != themeLight || fixed.m.th.dark {
		t.Fatalf("modes: %q %q dark=%v", auto.m.th.mode, fixed.m.th.mode, fixed.m.th.dark)
	}
}

func TestTheme_UnknownNameFallsBackToAuto(t *testing.T) {
	if mode, known := normalizeTheme("purple"); known || mode != themeAuto {
		t.Fatalf("got %q known=%v", mode, known)
	}
}

func TestDepth_ProfilesMapToDegradation(t *testing.T) {
	cases := map[colorprofile.Profile]tokens.Depth{
		colorprofile.TrueColor: tokens.TrueColor,
		colorprofile.ANSI256:   tokens.Color256,
		colorprofile.ANSI:      tokens.Color16,
		colorprofile.ASCII:     tokens.Mono,
		colorprofile.NoTTY:     tokens.Mono,
	}
	for profile, want := range cases {
		if got := depthOf(profile); got != want {
			t.Errorf("depthOf(%v) = %v, want %v", profile, got, want)
		}
	}
}

func TestDepth_LimitedTerminalsKeepSurfacesDistinct(t *testing.T) {
	for _, profile := range []colorprofile.Profile{colorprofile.ANSI256, colorprofile.ANSI} {
		h := newHarness(t, threeLists(), nil)
		h.send(tea.ColorProfileMsg{Profile: profile})
		r := h.m.th.res
		if r.Card == r.SelInactive || r.Card == r.Accent || r.SelInactive == r.Accent {
			t.Errorf("%v: selection surfaces collapsed: card=%v sel=%v accent=%v", profile, r.Card, r.SelInactive, r.Accent)
		}
		if profile == colorprofile.ANSI256 && r.Bg == r.Card {
			t.Errorf("%v: card must stay distinct from the window", profile)
		}
		h.requireText("1 Work")
	}
}

func TestNoColor_UsesAttributesForSelectionAndHover(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.send(tea.ColorProfileMsg{Profile: colorprofile.ASCII})
	if !h.m.th.noColor() {
		t.Fatal("ASCII profile must mean no colour")
	}
	if !containsSGR(h.m.frame, "7") {
		t.Fatal("the selection must use reverse video without colour")
	}
	r := h.regionOf(hitListsMenu, nil)
	h.hoverAt(r.x+1, r.y)
	if !containsSGR(h.m.frame, "4") {
		t.Fatal("hover must underline when colour is off")
	}
}

func TestNoColor_InactiveSelectionIsMarked(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.send(tea.ColorProfileMsg{Profile: colorprofile.ASCII})
	h.keys("l")
	if !strings.Contains(h.screen(), "› w1") && !strings.Contains(h.screen(), "›w1") {
		t.Fatalf("the selected row of an unfocused card needs a marker:\n%s", h.screen())
	}
}

func TestNoColor_HoveredLightsAreDistinguishable(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.send(tea.ColorProfileMsg{Profile: colorprofile.ASCII})
	h.hoverHeader(1)
	seen := map[string]hitKind{}
	for _, kind := range []hitKind{hitCardArchive, hitCardHide, hitCardMaximize} {
		r := h.regionOf(kind, forList(1))
		h.hoverAt(r.x, r.y)
		drawn := ansi.Cut(h.line(r.y), r.x, r.x+1)
		if other, dup := seen[drawn]; dup {
			t.Fatalf("hovered lights %d and %d both draw %q without color", other, kind, drawn)
		}
		seen[drawn] = kind
	}
}

func TestDialogBorderIsNeutralNotAccent(t *testing.T) {
	th := newTheme(themeDark, nil, cornersRounded)
	th.setProfile(colorprofile.TrueColor)
	frame := strings.Join(th.boxLines("Title", []string{"body"}, 12), "\n")
	if !strings.Contains(frame, fgSequence(th.res.Faint)) {
		t.Errorf("dialog border does not use the faint color:\n%q", frame)
	}
	if strings.Contains(frame, fgSequence(th.res.Accent)) {
		t.Errorf("dialog border uses the accent color:\n%q", frame)
	}
}

func fgSequence(c tokens.RGBA) string {
	return fmt.Sprintf("38;2;%d;%d;%d", c.R, c.G, c.B)
}

func TestMenuSurface_DiffersFromTheFieldAndFromTheSurfaceBehindIt(t *testing.T) {
	for _, mode := range []string{themeDark, themeLight} {
		for _, profile := range []colorprofile.Profile{colorprofile.TrueColor, colorprofile.ANSI256} {
			base := newTheme(mode, nil, cornersSquare)
			base.setProfile(profile)
			shown := func(c color.Color) color.Color { return profile.Convert(c) }
			for name, th := range map[string]*theme{"on a card": base, "in a dialog": base.dialog()} {
				t.Run(mode+" "+profile.String()+" "+name, func(t *testing.T) {
					menu := shown(th.menuSurface())
					if colorsEqual(menu, shown(th.fillOnCard)) {
						t.Errorf("the menu is drawn in the color of the field: %v", menu)
					}
					if colorsEqual(menu, shown(th.card)) {
						t.Errorf("the menu is drawn in the color of the surface behind it: %v", menu)
					}
				})
			}
		}
	}
}

func TestHoveredRows_StandOutFromTheirSurfaceAndKeepTheirTextReadable(t *testing.T) {
	cases := []struct {
		mode    string
		profile colorprofile.Profile
	}{
		{themeDark, colorprofile.TrueColor}, {themeLight, colorprofile.TrueColor},
		{themeDark, colorprofile.ANSI256}, {themeLight, colorprofile.ANSI256},
		{themeDark, colorprofile.ANSI},
	}
	for _, c := range cases {
		base := newTheme(c.mode, nil, cornersSquare)
		base.setProfile(c.profile)
		d := base.dialog()
		shown := func(col color.Color) color.Color { return c.profile.Convert(col) }
		rows := map[string]struct {
			th             *theme
			surface, hover color.Color
		}{
			"dialog row":      {d, d.card, d.hover},
			"card menu row":   {base, base.menuSurface(), base.hoverOn(base.menuSurface())},
			"dialog menu row": {d, d.menuSurface(), d.hoverOn(d.menuSurface())},
		}
		for name, r := range rows {
			t.Run(c.mode+" "+c.profile.String()+" "+name, func(t *testing.T) {
				if colorsEqual(shown(r.hover), shown(r.surface)) {
					t.Errorf("a hovered row looks like the rows around it: %v", shown(r.hover))
				}
				if colorsEqual(shown(r.hover), shown(r.th.text)) {
					t.Errorf("a hovered row is filled with the color of its text: %v", shown(r.hover))
				}
			})
		}
	}
}

func TestDialogTheme_FollowsTheTerminalBackground(t *testing.T) {
	th := newTheme(themeAuto, nil, cornersSquare)
	d := th.dialog()
	if !th.setBackground(false) {
		t.Fatal("an auto theme must follow a light background")
	}
	if rgbaOf(d.card) != rgbaOf(th.overlay) || rgbaOf(d.fillOnCard) != rgbaOf(th.bg) {
		t.Errorf("an open dialog kept the dark colors: card %v, field %v", d.card, d.fillOnCard)
	}
}

func TestItemTheme_ASelectedItemStandsOutFromItsCardAndItsNeighbours(t *testing.T) {
	for _, mode := range []string{themeDark, themeLight} {
		th := newTheme(mode, nil, cornersSquare)
		for name, around := range map[string]color.Color{"card": th.card, "resting item": th.itemFill} {
			if got := tokens.Contrast(rgbaOf(th.itemSelected), rgbaOf(around)); got < minStep {
				t.Errorf("%s: selected item against the %s contrast %.2f is below %v", mode, name, got, minStep)
			}
		}
	}
}

func TestLightTheme_TextStaysReadableOnHoveredChipsAndDialogMenus(t *testing.T) {
	th := newTheme(themeLight, nil, cornersSquare)
	d := th.dialog()
	cases := map[string]struct{ fg, bg color.Color }{
		"dim on a hovered chip":         {th.dim, th.hoverOnBg},
		"accent text on a hovered chip": {th.accentText, th.hoverOnBg},
		"dim on a dialog menu":          {d.dim, d.menuSurface()},
		"text on the inline menu":       {th.dim, th.menuSurface()},
	}
	for name, c := range cases {
		if got := tokens.Contrast(rgbaOf(c.fg), rgbaOf(c.bg)); got < 4.5 {
			t.Errorf("%s: contrast %.2f is below 4.5", name, got)
		}
	}
}

func TestLightTheme_ListChipsFollowAChosenFill(t *testing.T) {
	th := newTheme(themeLight, map[string]map[string]string{themeLight: {"fill": "#ff0000"}}, cornersSquare)
	if !colorsEqual(th.chipFill, th.fill) {
		t.Errorf("chip fill = %v, want the chosen fill %v", th.chipFill, th.fill)
	}
}
