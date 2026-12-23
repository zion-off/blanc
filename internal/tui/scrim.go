package tui

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

// scrim darkens everything drawn behind an overlay, so that the overlay can
// use a quiet surface and still stand out. 16 colors have no darker shades.
func (t *theme) scrim(screen string, width, height int) string {
	if !t.hasShades() {
		return screen
	}
	amount := scrimLight
	if t.dark {
		amount = scrimDark
	}
	shade := func(c color.Color) color.Color {
		if c == nil {
			return nil
		}
		return lipgloss.Darken(c, amount)
	}
	canvas := lipgloss.NewCanvas(width, height).Compose(lipgloss.NewLayer(screen))
	for y := range height {
		for x := range width {
			cell := canvas.CellAt(x, y)
			if cell == nil || cell.Width == 0 {
				continue
			}
			shaded := cell.Clone()
			shaded.Style.Fg, shaded.Style.Bg = shade(cell.Style.Fg), shade(cell.Style.Bg)
			canvas.SetCell(x, y, shaded)
		}
	}
	return canvas.Render()
}
