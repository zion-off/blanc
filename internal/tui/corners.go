package tui

import "strings"

const (
	cornersRounded = "rounded"
	cornersSquare  = "square"
)

type corners struct {
	name           string
	tl, tr, bl, br string
	h, v           string
	capL, capR     string
}

func normalizeCorners(name string) (string, bool) {
	switch c := strings.ToLower(strings.TrimSpace(name)); c {
	case cornersRounded, cornersSquare:
		return c, true
	case "round":
		return cornersRounded, true
	case "":
		return cornersRounded, true
	}
	return cornersRounded, false
}

func newCorners(name string) corners {
	name, _ = normalizeCorners(name)
	if name == cornersSquare {
		return corners{name: name, tl: "┌", tr: "┐", bl: "└", br: "┘", h: "─", v: "│", capL: " ", capR: " "}
	}
	return corners{name: name, tl: "╭", tr: "╮", bl: "╰", br: "╯", h: "─", v: "│", capL: "◖", capR: "◗"}
}

func (c corners) rounded() bool { return c.name == cornersRounded }

func (c corners) top(width int) string {
	return c.tl + strings.Repeat(c.h, max(0, width-2)) + c.tr
}

func (c corners) bottom(width int) string {
	return c.bl + strings.Repeat(c.h, max(0, width-2)) + c.br
}
