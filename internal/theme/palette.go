package theme

import (
	"fmt"
	"math"
	"slices"
)

type Variant string

const (
	Dark  Variant = "dark"
	Light Variant = "light"
)

var defaults = map[Variant]map[string]string{
	Dark: {
		"bg": "#1c1c1e", "card": "#2c2c2e", "line": "#ffffff17",
		"text": "#f5f5f7", "dim": "#a3a3a9", "faint": "#636366",
		"accent": "#2f6fdd", "accent_text": "#6aa8ff",
		"hover": "#ffffff0f", "fill": "#7676803d", "sel_inactive": "#3a3a3c", "overlay": "#323236",
		"open": "#a3a3a7", "prog": "#f6ad4a", "review": "#4cc3f0", "blocked": "#f48378", "closed": "#3ccf91", "live": "#f5d547",
		"light_archive": "#f48378", "light_hide": "#f6ad4a", "light_maximize": "#3ccf91",
	},
	Light: {
		"bg": "#dedcd1", "card": "#f0eee6", "line": "#d1cfc5",
		"text": "#141413", "dim": "#5a5956", "faint": "#b0aea5",
		"accent": "#92442d", "accent_text": "#92442d",
		"hover": "#1414130a", "fill": "#faf9f5", "sel_inactive": "#e5e1d3", "overlay": "#faf9f5",
		"open": "#61605d", "prog": "#9b4800", "review": "#336393", "blocked": "#bf150f", "closed": "#006f2e", "live": "#a14325",
		"light_archive": "#e5594f", "light_hide": "#e8a93a", "light_maximize": "#4eaa6b",
	},
}

func Defaults(v Variant) map[string]string {
	out := make(map[string]string, len(tokens))
	for token, value := range defaults[v] {
		out[token] = value
	}
	return out
}

type Resolved struct {
	Bg, Card, Line, Text, Dim, Faint          RGBA
	Accent, AccentText, Hover, Fill           RGBA
	SelInactive                               RGBA
	Open, Prog, Review, Blocked, Closed, Live RGBA
	LightArchive, LightHide, LightMaximize    RGBA
	LineOnBg, HoverOnBg, FillOnCard, OnAccent RGBA
	Overlay                                   RGBA
}

func Resolve(v Variant, overrides map[string]string) (Resolved, error) {
	raw := Defaults(v)
	for token, value := range overrides {
		if !IsToken(token) {
			return Resolved{}, fmt.Errorf("unknown color token %q", token)
		}
		if _, err := ParseHex(value); err != nil {
			return Resolved{}, fmt.Errorf("color %q: %w", token, err)
		}
		raw[token] = value
	}
	get := func(token string) RGBA {
		c, _ := ParseHex(raw[token])
		return c
	}
	r := Resolved{
		Bg: get("bg"), Card: get("card"), Text: get("text"), Dim: get("dim"), Faint: get("faint"),
		Accent: get("accent"), AccentText: get("accent_text"), SelInactive: get("sel_inactive"), Overlay: get("overlay"),
		Open: get("open"), Prog: get("prog"), Review: get("review"), Blocked: get("blocked"), Closed: get("closed"), Live: get("live"),
		LightArchive: get("light_archive"), LightHide: get("light_hide"), LightMaximize: get("light_maximize"),
		OnAccent: RGBA{255, 255, 255, 255},
	}
	r.Bg.A, r.Card.A, r.Text.A = 255, 255, 255
	line, hover, fill := get("line"), get("hover"), get("fill")
	r.Line, r.LineOnBg = line.Over(r.Card), line.Over(r.Bg)
	r.Hover, r.HoverOnBg = hover.Over(r.Card), hover.Over(r.Bg)
	r.Fill, r.FillOnCard = fill.Over(r.Bg), fill.Over(r.Card)
	return r, nil
}

func (r *Resolved) fields() []*RGBA {
	return []*RGBA{
		&r.Bg, &r.Card, &r.Line, &r.Text, &r.Dim, &r.Faint, &r.Accent, &r.AccentText, &r.Hover, &r.Fill,
		&r.SelInactive, &r.Open, &r.Prog, &r.Review, &r.Blocked, &r.Closed, &r.Live,
		&r.LineOnBg, &r.HoverOnBg, &r.FillOnCard, &r.OnAccent, &r.Overlay,
		&r.LightArchive, &r.LightHide, &r.LightMaximize,
	}
}

type Depth int

const (
	TrueColor Depth = iota
	Color256
	Color16
	Mono
)

func (d Depth) String() string {
	return [...]string{"truecolor", "256 colors", "16 colors", "no color"}[d]
}

func Degrade(r Resolved, d Depth) Resolved {
	switch d {
	case Color256:
		return degrade256(r)
	case Color16:
		return degrade16(r)
	}
	return r
}

func Distinct(c RGBA, d Depth, from ...RGBA) RGBA {
	if d != Color256 {
		return c
	}
	return separate(nearest(c, xterm256()), from...)
}

func degrade256(r Resolved) Resolved {
	for _, c := range r.fields() {
		*c = nearest(*c, xterm256())
	}
	r.Card = separate(r.Card, r.Bg)
	r.Hover = separate(r.Hover, r.Bg, r.Card)
	r.SelInactive = separate(r.SelInactive, r.Bg, r.Card, r.Hover)
	r.HoverOnBg = separate(r.HoverOnBg, r.Bg, r.Card)
	r.Fill = separate(r.Fill, r.Bg, r.Card, r.SelInactive)
	r.FillOnCard = separate(r.FillOnCard, r.Card, r.Hover, r.SelInactive)
	r.Overlay = separate(r.Overlay, r.Bg)
	r.Line = separate(r.Line, r.Card, r.SelInactive)
	r.LineOnBg = separate(r.LineOnBg, r.Bg, r.Card)
	return r
}

func separate(c RGBA, from ...RGBA) RGBA {
	if !slices.Contains(from, c) {
		return c
	}
	best, bestDist := c, math.MaxFloat64
	for _, candidate := range xterm256() {
		if slices.Contains(from, candidate) {
			continue
		}
		if d := distance(c, candidate); d < bestDist {
			best, bestDist = candidate, d
		}
	}
	return best
}

var ansi16 = [16]RGBA{
	{0, 0, 0, 255}, {205, 0, 0, 255}, {0, 205, 0, 255}, {205, 205, 0, 255},
	{0, 0, 238, 255}, {205, 0, 205, 255}, {0, 205, 205, 255}, {229, 229, 229, 255},
	{127, 127, 127, 255}, {255, 0, 0, 255}, {0, 255, 0, 255}, {255, 255, 0, 255},
	{92, 92, 255, 255}, {255, 0, 255, 255}, {0, 255, 255, 255}, {255, 255, 255, 255},
}

func degrade16(r Resolved) Resolved {
	const (
		black, red, green, yellow, blue = 0, 1, 2, 3, 4
		white, grey, brightBlue         = 7, 8, 12
		cyan, brightWhite, brightRed    = 6, 15, 9
	)
	pick := func(i int) RGBA { return ansi16[i] }
	light := luminance(r.Bg) > 0.5
	surface, raised, ink, quiet := pick(black), pick(grey), pick(brightWhite), pick(white)
	if light {
		surface, raised, ink, quiet = pick(brightWhite), pick(white), pick(black), pick(grey)
	}
	r.Bg, r.Card = surface, surface
	r.Line, r.LineOnBg = pick(grey), pick(grey)
	r.Text, r.Dim, r.Faint = ink, quiet, pick(grey)
	r.Accent, r.AccentText = pick(blue), pick(brightBlue)
	r.Hover, r.HoverOnBg, r.Fill, r.FillOnCard, r.SelInactive = raised, raised, raised, raised, raised
	r.Overlay = raised
	r.Open, r.Prog, r.Review, r.Blocked, r.Closed = quiet, pick(yellow), pick(cyan), pick(brightRed), pick(green)
	r.LightArchive, r.LightHide, r.LightMaximize = pick(brightRed), pick(yellow), pick(green)
	r.OnAccent = pick(brightWhite)
	return r
}

func luminance(c RGBA) float64 {
	channel := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
}

func Contrast(a, b RGBA) float64 {
	la, lb := luminance(a), luminance(b)
	return (math.Max(la, lb) + 0.05) / (math.Min(la, lb) + 0.05)
}

func distance(a, b RGBA) float64 {
	dr, dg, db := float64(a.R)-float64(b.R), float64(a.G)-float64(b.G), float64(a.B)-float64(b.B)
	return dr*dr*0.30 + dg*dg*0.59 + db*db*0.11
}

func nearest(c RGBA, palette []RGBA) RGBA {
	best, bestDist := palette[0], math.MaxFloat64
	for _, candidate := range palette {
		if d := distance(c, candidate); d < bestDist {
			best, bestDist = candidate, d
		}
	}
	return best
}

var xterm256Cache []RGBA

func xterm256() []RGBA {
	if xterm256Cache != nil {
		return xterm256Cache
	}
	palette := make([]RGBA, 0, 240)
	levels := [6]uint8{0, 95, 135, 175, 215, 255}
	for r := range 6 {
		for g := range 6 {
			for b := range 6 {
				palette = append(palette, RGBA{levels[r], levels[g], levels[b], 255})
			}
		}
	}
	for i := range 24 {
		v := uint8(8 + i*10)
		palette = append(palette, RGBA{v, v, v, 255})
	}
	xterm256Cache = palette
	return palette
}
