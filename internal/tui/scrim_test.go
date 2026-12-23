package tui

import (
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

func TestScrim_DarkensTheScreenAndKeepsItsText(t *testing.T) {
	for _, mode := range []string{themeDark, themeLight} {
		th := newTheme(mode, nil, cornersSquare)
		screen := th.paint(th.text, th.card, 0, "board")
		got := th.scrim(screen, 5, 1)
		if ansi.Strip(got) != "board" {
			t.Errorf("%s: the text changed: %q", mode, ansi.Strip(got))
		}
		cell := lipgloss.NewCanvas(5, 1).Compose(lipgloss.NewLayer(got)).CellAt(0, 0)
		if brightness(cell.Style.Bg) >= brightness(th.card) {
			t.Errorf("%s: the background was not darkened: %v", mode, cell.Style.Bg)
		}
	}
}

func TestScrim_LeavesA16ColorScreenAlone(t *testing.T) {
	th := newTheme(themeDark, nil, cornersSquare)
	th.setProfile(colorprofile.ANSI)
	screen := th.paint(th.text, th.card, 0, "board")
	if got := th.scrim(screen, 5, 1); got != screen {
		t.Errorf("scrim changed a 16 color screen: %q", got)
	}
}
