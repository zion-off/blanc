package tui

import (
	"image/color"
	"time"

	tea "charm.land/bubbletea/v2"
)

const (
	activityBlinkEvery = 500 * time.Millisecond
	activityRestEvery  = time.Second
	activityGap        = "  "
	activityPrefix     = "Updated "
)

type ActivitySettings struct {
	Show       bool
	LiveWithin time.Duration
	Blink      bool
}

type activityTickMsg struct{}

type activityClock struct {
	settings ActivitySettings
	lit      bool
}

func newActivityClock(settings ActivitySettings) *activityClock {
	return &activityClock{settings: settings, lit: true}
}

func (a *activityClock) enabled() bool { return a.settings.Show }

func (a *activityClock) isLive(last, now time.Time) bool {
	return a.settings.Show && a.settings.LiveWithin > 0 && !last.IsZero() && now.Sub(last) <= a.settings.LiveWithin
}

func (a *activityClock) start() tea.Cmd {
	if !a.enabled() {
		return nil
	}
	return a.schedule(false)
}

func (a *activityClock) tick(anyLive bool) tea.Cmd {
	blinking := anyLive && a.settings.Blink
	if blinking {
		a.lit = !a.lit
	} else {
		a.lit = true
	}
	return a.schedule(blinking)
}

func (a *activityClock) schedule(blinking bool) tea.Cmd {
	every := activityRestEvery
	if blinking {
		every = activityBlinkEvery
	}
	return tea.Tick(every, func(time.Time) tea.Msg { return activityTickMsg{} })
}

func (c *card) lastActivity() time.Time {
	last := c.list.UpdatedAt
	for _, it := range c.rows {
		if it.UpdatedAt.After(last) {
			last = it.UpdatedAt
		}
	}
	return last
}

func (c *controller) onActivityTick() tea.Cmd {
	live := false
	now := c.now()
	for _, id := range c.ws.shown {
		if cd, ok := c.ws.cards[id]; ok && cd.loaded && c.activity.isLive(cd.lastActivity(), now) {
			live = true
			break
		}
	}
	return c.activity.tick(live)
}

func (v *cardView) activityLabel(room int) string {
	if v.activity == nil || !v.activity.enabled() || !v.c.loaded {
		return ""
	}
	ago := updatedLabel(v.now, v.c.lastActivity())
	for _, label := range []string{activityPrefix + ago, ago} {
		if textWidth(label) <= room {
			return label
		}
	}
	return ""
}

func (v *cardView) activityStyle() (color.Color, attr) {
	if !v.activity.isLive(v.c.lastActivity(), v.now) || !v.activity.lit {
		return v.t.dim, 0
	}
	return v.t.live, attrBold
}

func (v *cardView) footerRight(l *ln, cw int, hidden string) {
	t := v.t
	room := cw - l.w
	gap := ""
	if hidden != "" {
		gap = activityGap
	}
	label := v.activityLabel(room - textWidth(hidden) - textWidth(gap) - 1)
	used := textWidth(hidden)
	if label != "" {
		used += textWidth(gap) + textWidth(label)
	}
	l.pad(t, t.card, room-used)
	l.put(t, t.dim, t.card, 0, hidden)
	if label == "" {
		return
	}
	l.pad(t, t.card, textWidth(gap))
	fg, a := v.activityStyle()
	l.put(t, fg, t.card, a, label)
}
