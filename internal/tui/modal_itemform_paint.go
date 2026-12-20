package tui

import "github.com/charmbracelet/x/ansi"

type itemFormPainter struct {
	th    *theme
	width int
}

func (p itemFormPainter) fieldWidth() int { return p.width - itemFormLabelWidth }

func (p itemFormPainter) block(content []string, attached bool) []string {
	rows := make([]string, 0, len(content)+2*inputFieldPadRows)
	for range inputFieldPadRows {
		rows = append(rows, p.padRow(lowerHalfBlock))
	}
	rows = append(rows, content...)
	for range inputFieldPadRows {
		if attached {
			rows = append(rows, p.th.cardPad(itemFormLabelWidth)+p.th.paint(nil, p.th.fillOnCard, 0, spaces(p.fieldWidth())))
			continue
		}
		rows = append(rows, p.padRow(upperHalfBlock))
	}
	return rows
}

func (p itemFormPainter) padRow(block string) string {
	return p.th.cardPad(itemFormLabelWidth) + p.th.halfPadRow(p.th.fillOnCard, p.th.card, block, p.fieldWidth())
}

func (p itemFormPainter) label(text string, shown, focused bool) string {
	if !shown {
		return p.th.cardPad(itemFormLabelWidth)
	}
	fg, a := p.th.dim, attr(0)
	if focused {
		fg, a = p.th.text, attrBold
	}
	return p.th.paint(fg, p.th.card, a, fit(text, itemFormLabelWidth))
}

func (p itemFormPainter) edge() string {
	return p.th.paint(nil, p.th.fillOnCard, 0, spaces(inputFieldPad))
}

func (p itemFormPainter) fieldFill(content string) string {
	text := p.fieldWidth() - 2*inputFieldPad
	row := ansi.Truncate(content, text, "")
	return p.edge() + row + p.th.paint(nil, p.th.fillOnCard, 0, spaces(text-textWidth(row))) + p.edge()
}

func (p itemFormPainter) indent(lines []string) []string {
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = p.th.cardPad(itemFormLabelWidth) + line
	}
	return out
}
