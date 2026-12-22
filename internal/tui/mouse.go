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
