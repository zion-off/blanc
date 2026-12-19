package tui

import (
	"image/color"
	"strings"
)

const noHover = -1

func paintLoading(t *theme, surface color.Color, padX, width int, progress string) string {
	return t.paint(t.dim, surface, 0, fit(spaces(padX)+strings.TrimSpace("Loading… "+progress), width))
}

type span struct{ start, end int }

func wrapText(s string, width int) []string {
	if width < 1 {
		return nil
	}
	var out []string
	for _, para := range strings.Split(s, "\n") {
		line := ""
		for _, word := range strings.Fields(para) {
			for textWidth(word) > width {
				if line != "" {
					out = append(out, line)
					line = ""
				}
				out = append(out, truncateHard(word, width))
				word = strings.TrimPrefix(word, truncateHard(word, width))
			}
			switch {
			case line == "":
				line = word
			case textWidth(line)+1+textWidth(word) <= width:
				line += " " + word
			default:
				out = append(out, line)
				line = word
			}
		}
		out = append(out, line)
	}
	return out
}

func truncateHard(s string, width int) string {
	var b strings.Builder
	w := 0
	for _, r := range s {
		rw := textWidth(string(r))
		if w+rw > width {
			break
		}
		b.WriteRune(r)
		w += rw
	}
	return b.String()
}

func alignRight(s string, width int) string {
	if textWidth(s) >= width {
		return fit(s, width)
	}
	return spaces(width-textWidth(s)) + s
}
