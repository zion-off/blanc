package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

type mouseKind int

const (
	mouseMotion mouseKind = iota
	mouseDrag
	mousePress
	mouseRelease
	mouseWheelUp
	mouseWheelDown
)

const (
	doubleClickWindow = 400 * time.Millisecond
	wheelStep         = 3
	cardWheelStep     = 2
	wheelGestureGap   = 300 * time.Millisecond
)

type modalMouse struct {
	x, y int
	kind mouseKind
}

func classify(msg tea.MouseMsg) (mouseKind, tea.Mouse, bool) {
	m := msg.Mouse()
	switch msg.(type) {
	case tea.MouseWheelMsg:
		switch m.Button {
		case tea.MouseWheelUp:
			return mouseWheelUp, m, true
		case tea.MouseWheelDown:
			return mouseWheelDown, m, true
		}
	case tea.MouseMotionMsg:
		if m.Button == tea.MouseLeft {
			return mouseDrag, m, true
		}
		return mouseMotion, m, true
	case tea.MouseClickMsg:
		if m.Button == tea.MouseLeft {
			return mousePress, m, true
		}
	case tea.MouseReleaseMsg:
		return mouseRelease, m, true
	}
	return 0, m, false
}

type clickTracker struct {
	now    func() time.Time
	lastAt time.Time
	lastX  int
	lastY  int
	count  int
}

func newClickTracker(now func() time.Time) *clickTracker {
	return &clickTracker{now: now}
}

func (c *clickTracker) reset() { c.count = 0 }

func (c *clickTracker) register(x, y int) int {
	at := c.now()
	if c.count > 0 && x == c.lastX && y == c.lastY && at.Sub(c.lastAt) <= doubleClickWindow {
		c.count++
	} else {
		c.count = 1
	}
	c.lastAt, c.lastX, c.lastY = at, x, y
	return c.count
}

// wheelGesture remembers what a run of wheel events scrolls, a card or the
// grid around the cards, so that the run does not pass from one to the other.
// A terminal does not say where a run ends, so a pause ends it.
type wheelGesture struct {
	now  func() time.Time
	at   time.Time
	card cardID
}

func (g *wheelGesture) running() bool { return !g.at.IsZero() && g.now().Sub(g.at) <= wheelGestureGap }

func (g *wheelGesture) scrollsCard(card cardID) bool { return g.running() && g.card == card }

// scrollsGrid reports a run over the grid. Cards move under the pointer as
// the grid scrolls, so where the pointer is does not end it.
func (g *wheelGesture) scrollsGrid() bool { return g.running() && g.card == noCard }

func (g *wheelGesture) take(card cardID) { g.at, g.card = g.now(), card }
