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

	bg, card, line, lineOnBg, text, dim, faint color.Color
	accent, accentText, hover, hoverOnBg, fill color.Color
	fillOnCard, selInactive, onAccent          color.Color
	open, prog, review, blocked, closed        color.Color
	none                                       color.Color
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
	t.open, t.prog, t.review, t.blocked, t.closed = c(r.Open), c(r.Prog), c(r.Review), c(r.Blocked), c(r.Closed)
}

func (t *theme) noColor() bool { return t.depth == tokens.Mono }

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
	domain.StatusTodo:       func(t *theme) color.Color { return t.open },
	"someday":               func(t *theme) color.Color { return t.open },
	domain.StatusCancelled:  func(t *theme) color.Color { return t.open },
	domain.StatusInProgress: func(t *theme) color.Color { return t.prog },
	"in-review":             func(t *theme) color.Color { return t.review },
	domain.StatusBlocked:    func(t *theme) color.Color { return t.blocked },
	domain.StatusDone:       func(t *theme) color.Color { return t.closed },
	"shipped":               func(t *theme) color.Color { return t.closed },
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
	sb strings.Builder
	w  int
}

func (l *ln) put(t *theme, fg, bg color.Color, a attr, s string) {
	l.sb.WriteString(t.paint(fg, bg, a, s))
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

func (l *ln) String() string { return l.sb.String() }
