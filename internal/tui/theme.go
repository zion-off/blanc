package tui

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/zion-off/blanc/internal/domain"
	tokens "github.com/zion-off/blanc/internal/theme"
)

const (
	themeAuto  = "auto"
	themeLight = "light"
	themeDark  = "dark"
)

type theme struct {
	mode      string
	dark      bool
	overrides map[string]map[string]string
	depth     tokens.Depth
	corners   corners
	res       tokens.Resolved
	warnings  []string
	dlg       *theme

	bg, card, line, lineOnBg, text, dim, faint color.Color
	accent, accentText, hover, hoverOnBg, fill color.Color
	fillOnCard, selInactive, onAccent          color.Color
	itemFill, itemHover, itemSelected          color.Color
	overlay                                    color.Color
	chipFill, chipHover                        color.Color
	open, prog, review, blocked, closed, live  color.Color
	none                                       color.Color
	lightArchive, lightHide, lightMaximize     color.Color
}

func normalizeTheme(name string) (mode string, known bool) {
	switch m := strings.ToLower(strings.TrimSpace(name)); m {
	case themeLight, themeDark, themeAuto:
		return m, true
	case "":
		return themeAuto, true
	}
	return themeAuto, false
}

func newTheme(mode string, overrides map[string]map[string]string, cornerName string) *theme {
	t := &theme{mode: mode, overrides: overrides, none: lipgloss.NoColor{}, corners: newCorners(cornerName)}
	t.dark = mode != themeLight
	t.rebuild()
	return t
}

func (t *theme) variant() tokens.Variant {
	if t.dark {
		return tokens.Dark
	}
	return tokens.Light
}

func (t *theme) rebuild() {
	res, err := tokens.Resolve(t.variant(), t.overrides[string(t.variant())])
	if err != nil {
		t.warnings = append(t.warnings, err.Error())
		res, _ = tokens.Resolve(t.variant(), nil)
	}
	t.res = tokens.Degrade(res, t.depth)
	c := func(v tokens.RGBA) color.Color { return lipgloss.Color(v.String()) }
	r := t.res
	t.bg, t.card, t.line, t.lineOnBg = c(r.Bg), c(r.Card), c(r.Line), c(r.LineOnBg)
	t.text, t.dim, t.faint = c(r.Text), c(r.Dim), c(r.Faint)
	t.accent, t.accentText = c(r.Accent), c(r.AccentText)
	t.hover, t.hoverOnBg, t.fill, t.fillOnCard = c(r.Hover), c(r.HoverOnBg), c(r.Fill), c(r.FillOnCard)
	t.selInactive, t.onAccent = c(r.SelInactive), c(r.OnAccent)
	t.open, t.prog, t.review, t.blocked, t.closed, t.live = c(r.Open), c(r.Prog), c(r.Review), c(r.Blocked), c(r.Closed), c(r.Live)
	t.lightArchive, t.lightHide, t.lightMaximize = c(r.LightArchive), c(r.LightHide), c(r.LightMaximize)
	t.rebuildItems()
	t.rebuildChips()
	t.overlay = c(r.Overlay)
	t.rebuildDialog()
}

// rebuildItems picks the fills of item cards: a resting fill and a step off
// it, unless the user chose a color for that state.
func (t *theme) rebuildItems() {
	t.itemFill, t.itemHover, t.itemSelected = t.fillOnCard, t.menuSurface(), t.menuSurface()
	chosen := t.overrides[string(t.variant())]
	if _, ok := chosen["hover"]; ok {
		t.itemHover = t.hoverOnBg
	}
	if _, ok := chosen["sel_inactive"]; ok {
		t.itemSelected = t.selInactive
	}
	if t.depth == tokens.Color16 {
		t.itemHover = t.card
	}
}

// On a light theme the items are near white, which a chip on the background
// must not be, unless the user chose the fill.
func (t *theme) rebuildChips() {
	t.chipFill, t.chipHover = t.fill, t.glow(t.fill)
	if _, chosen := t.overrides[string(t.variant())]["fill"]; !chosen && !t.dark && t.hasShades() {
		t.chipFill, t.chipHover = t.card, t.itemSelected
	}
}

func (t *theme) rebuildDialog() {
	if t.dlg == nil {
		t.dlg = &theme{}
	}
	d := t.dlg
	*d = *t
	d.dlg = d
	d.card = t.overlay
	if t.hasShades() {
		d.fillOnCard = t.fieldOn(d.card)
		d.hover = lipgloss.Color(tokens.Distinct(rgbaOf(t.overlayHover()), t.depth, rgbaOf(d.card)).String())
		return
	}
	d.fillOnCard = t.card
	d.hover = d.hoverOn(d.card)
}

// A light palette can give a dialog the color of the item fill, so a field
// takes whichever of that and the background is further from the surface.
func (t *theme) fieldOn(surface color.Color) color.Color {
	contrast := func(c color.Color) float64 { return tokens.Contrast(rgbaOf(c), rgbaOf(surface)) }
	if contrast(t.fillOnCard) > contrast(t.bg) {
		return t.fillOnCard
	}
	return t.bg
}

func (t *theme) overlayHover() color.Color {
	if t.dark {
		return lipgloss.Lighten(t.overlay, menuLighten)
	}
	return lipgloss.Darken(t.overlay, menuDarken)
}

func (t *theme) noColor() bool { return t.depth == tokens.Mono }

func (t *theme) hasShades() bool { return t.depth != tokens.Color16 && !t.noColor() }

func (t *theme) pulse(level float64) color.Color {
	return lipgloss.Color(tokens.Mix(t.res.Dim, t.res.Live, level).String())
}

func (t *theme) setBackground(isDark bool) bool {
	if t.mode != themeAuto || t.dark == isDark {
		return false
	}
	t.dark = isDark
	t.rebuild()
	return true
}

func (t *theme) setProfile(p colorprofile.Profile) bool {
	depth := depthOf(p)
	if depth == t.depth {
		return false
	}
	t.depth = depth
	t.rebuild()
	return true
}

func depthOf(p colorprofile.Profile) tokens.Depth {
	switch p {
	case colorprofile.TrueColor:
		return tokens.TrueColor
	case colorprofile.ANSI256:
		return tokens.Color256
	case colorprofile.ANSI:
		return tokens.Color16
	}
	return tokens.Mono
}

var statusTokens = map[string]func(*theme) color.Color{
	"in-review":          func(t *theme) color.Color { return t.review },
	domain.StatusBlocked: func(t *theme) color.Color { return t.blocked },
}

func (t *theme) statusColor(s domain.Status) color.Color {
	if pick, ok := statusTokens[s.Key]; ok {
		return pick(t)
	}
	switch s.Category {
	case domain.CategoryActive:
		return t.prog
	case domain.CategoryClosed:
		return t.closed
	}
	return t.open
}

type attr uint8

const (
	attrBold attr = 1 << iota
	attrItalic
	attrUnderline
	attrStrike
	attrReverse
	attrFaint
)

func (t *theme) style(fg, bg color.Color, a attr) lipgloss.Style {
	s := lipgloss.NewStyle()
	if fg != nil {
		s = s.Foreground(fg)
	}
	if bg != nil {
		s = s.Background(bg)
	}
	return s.Bold(a&attrBold != 0).Italic(a&attrItalic != 0).Underline(a&attrUnderline != 0).
		Strikethrough(a&attrStrike != 0).Reverse(a&attrReverse != 0).Faint(a&attrFaint != 0)
}

func (t *theme) paint(fg, bg color.Color, a attr, s string) string {
	if s == "" {
		return ""
	}
	return t.style(fg, bg, a).Render(s)
}

const (
	menuLighten = 0.08
	menuDarken  = 0.05
	minStep     = 1.1
	scrimDark   = 0.5
	scrimLight  = 0.2
)

func (t *theme) dialog() *theme { return t.dlg }

func (t *theme) menuSurface() color.Color {
	field := t.fillOnCard
	if t.depth == tokens.Color16 || t.noColor() {
		return field
	}
	menu := lipgloss.Darken(field, menuDarken)
	if brightness(field) >= brightness(t.card) {
		if lighter := lipgloss.Lighten(field, menuLighten); tokens.Contrast(rgbaOf(lighter), rgbaOf(field)) >= minStep {
			menu = lighter
		}
	}
	menu = lipgloss.Color(tokens.Distinct(rgbaOf(menu), t.depth, rgbaOf(field), rgbaOf(t.card)).String())
	if tokens.Contrast(rgbaOf(menu), rgbaOf(t.card)) < minStep {
		return t.selInactive
	}
	return menu
}

func (t *theme) hoverOn(surface color.Color) color.Color {
	if t.depth != tokens.Color16 {
		return t.glow(surface)
	}
	if colorsEqual(surface, t.bg) {
		return t.fill
	}
	return t.bg
}

func rgbaOf(c color.Color) tokens.RGBA {
	r, g, b, _ := c.RGBA()
	return tokens.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 255}
}

func colorsEqual(a, b color.Color) bool {
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	return ar == br && ag == bg && ab == bb
}

func brightness(c color.Color) uint32 {
	r, g, b, _ := c.RGBA()
	return r + g + b
}

func (t *theme) glow(c color.Color) color.Color {
	if t.dark {
		return lipgloss.Lighten(c, 0.22)
	}
	return lipgloss.Darken(c, 0.16)
}

func (t *theme) hoverText(fg color.Color, hovered bool) (color.Color, attr) {
	switch {
	case !hovered:
		return fg, 0
	case t.noColor():
		return fg, attrUnderline
	}
	return t.glow(fg), 0
}

type ln struct {
	buf []byte
	w   int
}

func (l *ln) put(t *theme, fg, bg color.Color, a attr, s string) {
	l.write(t.paint(fg, bg, a, s))
	l.w += textWidth(s)
}

func (l *ln) raw(s string) {
	l.write(s)
	l.w += textWidth(s)
}

func (l *ln) pad(t *theme, bg color.Color, n int) {
	if n > 0 {
		l.put(t, nil, bg, 0, spaces(n))
	}
}

func (l *ln) fillTo(t *theme, bg color.Color, width int) {
	l.pad(t, bg, width-l.w)
}

func (l *ln) write(s string) { l.buf = append(l.buf, s...) }

func (l *ln) String() string { return string(l.buf) }

func (t *theme) faded(fg, surface color.Color) (color.Color, attr) {
	if colorsEqual(surface, t.accent) || t.noColor() {
		return fg, attrFaint
	}
	return t.faint, 0
}

func (t *theme) pending(surface color.Color) (color.Color, attr) {
	if colorsEqual(surface, t.accent) && !t.noColor() {
		return t.onAccent, attrFaint
	}
	return t.dim, 0
}

type painter func(fg color.Color, a attr, s string)

func (p painter) pad(n int) {
	if n > 0 {
		p(nil, 0, spaces(n))
	}
}

type savingMark bool

func (m savingMark) painter(l *ln, t *theme, bg color.Color) painter {
	if m {
		return l.fadedPainter(t, bg)
	}
	return l.painter(t, bg)
}

func (l *ln) painter(t *theme, bg color.Color) painter {
	return func(fg color.Color, a attr, s string) { l.put(t, fg, bg, a, s) }
}

func (l *ln) fadedPainter(t *theme, bg color.Color) painter {
	return func(fg color.Color, a attr, s string) {
		faded, f := t.faded(fg, bg)
		l.put(t, faded, bg, a|f, s)
	}
}

func (l *ln) putPending(t *theme, bg color.Color, s string) {
	fg, a := t.pending(bg)
	l.put(t, fg, bg, a, s)
}
