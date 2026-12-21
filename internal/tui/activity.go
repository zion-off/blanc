package tui

import (
	"image/color"
	"math"
	"time"

	tea "charm.land/bubbletea/v2"
)

const (
	activityPulsePeriod = 2 * time.Second
	activityFrameEvery  = 100 * time.Millisecond
	activityRestEvery   = time.Second
	activityGap         = "  "
	activityPrefix      = "Updated "
)

type ActivitySettings struct {
	Show       bool
	LiveWithin time.Duration
	Fade       bool
	// AutoHideAfterDays hides the card of a list that has not changed for
	// that many days; 0 hides none.
	AutoHideAfterDays int
}

type activityTickMsg struct{}

type activityClock struct {
	settings ActivitySettings
	level    float64
}

func newActivityClock(settings ActivitySettings) *activityClock {
	return &activityClock{settings: settings, level: 1}
}

func (a *activityClock) enabled() bool { return a != nil && a.settings.Show }

// needed reports whether anything waits for the clock: the activity shown
// on the cards, or the auto-hide.
func (a *activityClock) needed() bool {
	return a.enabled() || a.settings.AutoHideAfterDays > 0
}

func (a *activityClock) isLive(last, now time.Time) bool {
	return a.enabled() && a.settings.LiveWithin > 0 && !last.IsZero() && now.Sub(last) <= a.settings.LiveWithin
}

func (a *activityClock) start() tea.Cmd {
	if !a.needed() {
		return nil
	}
	return a.schedule(activityRestEvery)
}

func (a *activityClock) tick(anyLive bool, now time.Time) tea.Cmd {
	a.level = 1
	if anyLive && a.settings.Fade {
		a.level = pulseLevel(now)
		return a.schedule(activityFrameEvery)
	}
	return a.schedule(activityRestEvery)
}

func pulseLevel(now time.Time) float64 {
	phase := float64(now.UnixNano()%int64(activityPulsePeriod)) / float64(activityPulsePeriod)
	return (1 + math.Cos(2*math.Pi*phase)) / 2
}

func (a *activityClock) schedule(every time.Duration) tea.Cmd {
	return tea.Tick(every, func(time.Time) tea.Msg { return activityTickMsg{} })
}

func (c *card) lastActivity() time.Time {
	last := c.list.UpdatedAt
	for _, it := range c.all {
		if it.UpdatedAt.After(last) {
			last = it.UpdatedAt
		}
	}
	return last
}

func (c *controller) onActivityTick() tea.Cmd {
	c.hideIdle()
	live := false
	now := c.now()
	for _, id := range c.ws.shown {
		if cd, ok := c.ws.cards[id]; ok && cd.loaded && c.activity.isLive(c.ws.lastActivity(id), now) {
			live = true
			break
		}
	}
	return c.activity.tick(live, now)
}

func (v *cardView) activityLabel(last time.Time, room int) string {
	if !v.activity.enabled() || !v.c.loaded {
		return ""
	}
	ago := updatedLabel(v.now, last)
	for _, label := range []string{activityPrefix + ago, ago} {
		if textWidth(label) <= room {
			return label
		}
	}
	return ""
}

func (v *cardView) activityStyle(last time.Time) (color.Color, attr) {
	if !v.activity.isLive(last, v.now) {
		return v.t.dim, 0
	}
	if v.t.noColor() {
		if v.activity.level < 0.5 {
			return v.t.dim, 0
		}
		return v.t.live, attrBold
	}
	return v.t.pulse(v.activity.level), 0
}

func (v *cardView) footerRight(l *ln, cw int, hidden string) {
	t := v.t
	room := cw - l.w
	gap := ""
	if hidden != "" {
		gap = activityGap
	}
	last := v.last
	label := v.activityLabel(last, room-textWidth(hidden)-textWidth(gap)-1)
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
	fg, a := v.activityStyle(last)
	l.put(t, fg, t.card, a, label)
}
