package theme

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

var tokens = []string{
	"bg", "card", "line", "text", "dim", "faint",
	"accent", "accent_text", "hover", "fill", "sel_inactive", "overlay",
	"open", "prog", "review", "blocked", "closed", "live",
	"light_archive", "light_hide", "light_maximize",
}

func Tokens() []string { return slices.Clone(tokens) }

func IsToken(name string) bool { return slices.Contains(tokens, name) }

type RGBA struct {
	R, G, B, A uint8
}

func (c RGBA) String() string {
	if c.A == 255 {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}

func ParseHex(s string) (RGBA, error) {
	digits, ok := strings.CutPrefix(strings.TrimSpace(s), "#")
	if !ok {
		return RGBA{}, fmt.Errorf("color %q must start with #", s)
	}
	switch len(digits) {
	case 3:
		digits = string([]byte{digits[0], digits[0], digits[1], digits[1], digits[2], digits[2]}) + "ff"
	case 6:
		digits += "ff"
	case 8:
	default:
		return RGBA{}, fmt.Errorf("color %q must be #rgb, #rrggbb or #rrggbbaa", s)
	}
	v, err := strconv.ParseUint(digits, 16, 32)
	if err != nil {
		return RGBA{}, fmt.Errorf("color %q is not valid hex", s)
	}
	return RGBA{R: uint8(v >> 24), G: uint8(v >> 16), B: uint8(v >> 8), A: uint8(v)}, nil
}

func (c RGBA) Over(backdrop RGBA) RGBA {
	if c.A == 255 {
		return c
	}
	blend := func(fg, bg uint8) uint8 {
		return uint8((int(fg)*int(c.A) + int(bg)*(255-int(c.A)) + 127) / 255)
	}
	return RGBA{R: blend(c.R, backdrop.R), G: blend(c.G, backdrop.G), B: blend(c.B, backdrop.B), A: 255}
}

func Mix(from, to RGBA, amount float64) RGBA {
	amount = min(max(amount, 0), 1)
	blend := func(a, b uint8) uint8 {
		return uint8(float64(a) + (float64(b)-float64(a))*amount + 0.5)
	}
	return RGBA{R: blend(from.R, to.R), G: blend(from.G, to.G), B: blend(from.B, to.B), A: blend(from.A, to.A)}
}
