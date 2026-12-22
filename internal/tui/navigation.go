package tui

func moveCursor(a action, current, count, page int) int {
	if count == 0 {
		return 0
	}
	switch a.Kind {
	case actDown:
		current += a.repeat()
	case actUp:
		current -= a.repeat()
	case actTop:
		current = 0
		if a.Count > 0 {
			current = a.Count - 1
		}
	case actBottom:
		current = count - 1
		if a.Count > 0 {
			current = a.Count - 1
		}
	case actHalfPageDown:
		current += max(1, page/2) * a.repeat()
	case actHalfPageUp:
		current -= max(1, page/2) * a.repeat()
	}
	return clamp(current, 0, count-1)
}

func isNavigation(k actionKind) bool {
	switch k {
	case actDown, actUp, actTop, actBottom, actHalfPageDown, actHalfPageUp:
		return true
	}
	return false
}

type viewport struct {
	offset int
}

func (v *viewport) reveal(index, rows, count int) {
	if rows <= 0 {
		return
	}
	v.revealSpan(index, index+1, rows, count)
}

func (v *viewport) revealSpan(top, bottom, rows, count int) {
	if rows <= 0 {
		return
	}
	v.offset = min(max(v.offset, bottom-rows), top)
	v.clamp(rows, count)
}

func (v *viewport) scroll(delta, rows, count int) {
	v.offset += delta
	v.clamp(rows, count)
}

func (v *viewport) clamp(rows, count int) {
	v.offset = clamp(v.offset, 0, max(0, count-rows))
}
