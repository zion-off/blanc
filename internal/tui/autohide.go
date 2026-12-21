package tui

import (
	"fmt"
	"log/slog"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/domain"
)

const (
	day = 24 * time.Hour
	// maxAutoHideDays caps the configured days below what a duration holds.
	maxAutoHideDays = 100 * 365
)

// listActivity is when a list last changed, as far as the view knows.
type listActivity struct {
	id   int64
	last time.Time
}

// latest returns the latest of its times.
func latest(times ...time.Time) time.Time {
	var out time.Time
	for _, t := range times {
		if t.After(out) {
			out = t
		}
	}
	return out
}

// autoHider hides the card of a list that stayed idle for the configured
// number of days, unless the list's auto-hide switch is off. It hides a
// list once for each quiet spell: a card shown again by hand stays until
// the list changes and goes quiet again.
type autoHider struct {
	after time.Duration
	off   map[int64]bool
	// settled holds the last activity each list was found idle at.
	settled map[int64]time.Time
	prefs   autoHideSwitches
	log     *slog.Logger
}

func newAutoHider(days int, prefs autoHideSwitches, log *slog.Logger) *autoHider {
	a := &autoHider{after: time.Duration(clamp(days, 0, maxAutoHideDays)) * day, off: map[int64]bool{}, settled: map[int64]time.Time{}, prefs: prefs, log: log}
	ids, err := prefs.AutoHideOff()
	if err != nil {
		log.Warn("auto-hide switches not restored", "error", err)
	}
	for _, id := range ids {
		a.off[id] = true
	}
	return a
}

func (a *autoHider) enabled() bool { return a.after > 0 }

func (a *autoHider) isOn(id int64) bool { return a.enabled() && !a.off[id] }

func (a *autoHider) idle(last, now time.Time) bool {
	return !last.IsZero() && now.Sub(last) >= a.after
}

// due returns the lists to hide now: those with auto-hide on that have
// been idle long enough and were not found idle at the same activity
// before.
func (a *autoHider) due(lists []listActivity, now time.Time) []int64 {
	var out []int64
	for _, l := range lists {
		if !a.isOn(l.id) || !a.idle(l.last, now) || !l.last.After(a.settled[l.id]) {
			continue
		}
		a.settled[l.id] = l.last
		out = append(out, l.id)
	}
	return out
}

// toggle turns the switch of a list over and remembers it. A list switched
// back on counts as settled at its current activity, so its card does not
// vanish under the pointer.
func (a *autoHider) toggle(id int64, last time.Time) (on bool) {
	on = a.off[id]
	if on {
		delete(a.off, id)
		a.settled[id] = latest(a.settled[id], last)
	} else {
		a.off[id] = true
	}
	if err := a.prefs.SetAutoHide(id, on); err != nil {
		a.log.Warn("auto-hide switch not saved", "list_id", id, "on", on, "error", err)
	}
	return on
}

// hideIdle hides the cards of the lists that went idle. No card goes away
// while someone works on it: the maximized card, which holds the inspector
// and its editor, stays, and nothing hides while a dialog or popover is
// open. Those cards are not counted as found idle, so they hide on a later
// check.
func (c *controller) hideIdle() {
	if !c.autoHide.enabled() || c.ov.modals.open() || c.ov.popover != nil {
		return
	}
	lists := make([]listActivity, 0, len(c.ws.lists))
	for _, l := range c.ws.lists {
		if l.ID == c.ws.maxed {
			continue
		}
		lists = append(lists, listActivity{id: l.ID, last: c.ws.lastActivity(l.ID)})
	}
	for _, id := range c.autoHide.due(lists, c.now()) {
		if c.ws.conceal(id) {
			c.log.Info("card hidden after inactivity", "list_id", id)
		}
	}
}

// revealChanged notes the activity of the lists a change touches and shows
// the view's lists among them that were hidden. It returns what to read.
func (c *controller) revealChanged(change domain.Change) reloadPlan {
	lists := changedLists(change)
	c.ws.hear(lists, c.now())
	var shown []int64
	for _, id := range lists {
		if c.ws.inView(id) && c.ws.show(id) {
			c.log.Info("hidden card shown after a change", "list_id", id)
			shown = append(shown, id)
		}
	}
	if len(shown) == 0 {
		return reloadPlan{}
	}
	c.ws.fixFocus()
	return plan(false, shown...)
}

// changedLists returns the lists a change counts as activity of: the list
// of a list change that leaves it in place, and both lists of an item
// change.
func changedLists(change domain.Change) []int64 {
	var ids []int64
	switch {
	case change.Entity == domain.EntityList && change.Op != domain.OpDeleted:
		ids = append(ids, change.ListID)
	case change.Entity == domain.EntityItem:
		ids = append(ids, change.ListID, change.PreviousListID)
	}
	out := ids[:0]
	for _, id := range ids {
		if id != 0 {
			out = append(out, id)
		}
	}
	return out
}

func (c *controller) toggleAutoHide(a action) tea.Cmd {
	cd, ok := c.card(a)
	if !ok {
		return nil
	}
	if !c.autoHide.enabled() {
		return c.notify("Auto-hide is off in your configuration.", false)
	}
	on := c.autoHide.toggle(cd.list.ID, c.ws.lastActivity(cd.list.ID))
	c.log.Info("auto-hide switched", "list_id", cd.list.ID, "on", on)
	if on {
		return c.notify(fmt.Sprintf("“%s” hides after %s without changes.", cd.list.Name, daysLabel(c.autoHide.after)), false)
	}
	return c.notify(fmt.Sprintf("“%s” stays shown when it is quiet.", cd.list.Name), false)
}

func daysLabel(d time.Duration) string {
	if days := int(d / day); days != 1 {
		return fmt.Sprintf("%d days", days)
	}
	return "a day"
}
