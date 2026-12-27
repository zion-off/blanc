package tui

// cardHeader is the first line of a card.
type cardHeader interface {
	line(v *cardView) string
	emitHits(v *cardView)
}

type listHeader struct{}

func (listHeader) line(v *cardView) string { return v.headerLine() }

func (listHeader) emitHits(v *cardView) { v.emitHeaderHits() }

// columnHeader names the status of a column and counts its items.
type columnHeader struct{}

func (columnHeader) line(v *cardView) string {
	t := v.t
	bg := v.headerBackground()
	l := v.innerOn(bg, func(l *ln, cw int) {
		status := v.statuses.get(v.c.status)
		count := " " + itoa(len(v.c.rows))
		var a attr
		if v.focused {
			a = attrBold
			if t.noColor() {
				a |= attrReverse
			}
		}
		l.put(t, t.statusColor(status), bg, a, fit(status.Name, min(textWidth(status.Name), cw-cardPadX-textWidth(count))))
		l.put(t, t.dim, bg, 0, count)
	})
	return l.String()
}

func (columnHeader) emitHits(v *cardView) {
	v.emit(rect{0, 0, v.rect.w, v.c.bodyTop()}, hitTarget{kind: hitCardTop, card: v.c.id})
}
