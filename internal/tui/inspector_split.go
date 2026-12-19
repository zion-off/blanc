package tui

type inspectorSplit struct {
	width int
}

func (s inspectorSplit) widthFor(cardW int) int {
	if cardW < inspectorMin {
		return 0
	}
	want := s.width
	if want == 0 {
		want = inspectorWide
	}
	return boundInspector(cardW, want)
}

func (s *inspectorSplit) moveDivider(cardW, dividerX int) {
	if cardW < inspectorMin {
		return
	}
	s.width = boundInspector(cardW, cardW-dividerX)
}

func boundInspector(cardW, want int) int {
	return clamp(want, inspectorWide, cardW-listMinWidth)
}
