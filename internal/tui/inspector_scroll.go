package tui

type inspectorScroll struct {
	item   int64
	offset int
}

func (s *inspectorScroll) by(delta int) { s.offset = max(0, s.offset+delta) }

func (s *inspectorScroll) resolve(item int64, total, visible, revealFrom, revealTo int) int {
	if s.item != item {
		s.item, s.offset = item, 0
	}
	if revealTo >= 0 {
		if revealTo >= s.offset+visible {
			s.offset = revealTo - visible + 1
		}
		if revealFrom < s.offset {
			s.offset = revealFrom
		}
	}
	s.offset = clamp(s.offset, 0, max(0, total-visible))
	return s.offset
}
