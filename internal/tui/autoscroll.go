package tui

import (
	"log/slog"
	"slices"

	"github.com/zion-off/blanc/internal/domain"
)

// AutoScrollSettings says when a card scrolls past its leading finished
// items, and which statuses count as finished.
type AutoScrollSettings struct {
	When domain.AutoScrollMode
	// Statuses are the keys of the statuses to scroll past; nil means every
	// status of the closed category.
	Statuses []string
}

// scrollAnchor is the item a card scrolls to on its own, and whether the card
// still moves with it.
type scrollAnchor struct {
	placed, follows, following bool
	item                       int64
	logged                     bool
}

func (a *scrollAnchor) picked(id int64) { a.following = a.follows && id == a.item }

func (a *scrollAnchor) stop() { a.following = false }

// autoScroller selects the first unfinished item of a card and scrolls it to
// the top: once when the card is first drawn, and when following, again each
// time that item changes until someone scrolls or selects another.
type autoScroller struct {
	when     domain.AutoScrollMode
	statuses []string
	// held keeps cards still while someone works on one.
	held bool
	log  *slog.Logger
}

func newAutoScroller(s AutoScrollSettings, log *slog.Logger) *autoScroller {
	return &autoScroller{when: s.When, statuses: s.Statuses, log: log}
}

func (a *autoScroller) enabled() bool {
	return a != nil && (a.when == domain.AutoScrollOpen || a.when == domain.AutoScrollFollow)
}

func (a *autoScroller) skips(it domain.Item, book *statusBook) bool {
	if a.statuses == nil {
		return book.get(it.Status).Closed()
	}
	return slices.Contains(a.statuses, it.Status)
}

// checkStatuses logs the configured statuses the store does not have.
func (a *autoScroller) checkStatuses(book *statusBook) {
	if !a.enabled() {
		return
	}
	for _, key := range a.statuses {
		if _, ok := book.byKey[key]; !ok {
			a.log.Warn("auto-scroll status does not exist", "status", key)
		}
	}
}

func (a *autoScroller) apply(c *card, book *statusBook, resized bool) {
	if !a.enabled() || !c.traits.autoScrolls {
		return
	}
	a.logFollowing(c)
	if a.held || !c.loaded || c.filterActive() || c.bodyRows <= 0 || len(c.rows) == 0 {
		return
	}
	if c.anchor.placed && !c.anchor.follows {
		return
	}
	first := slices.IndexFunc(c.rows, func(it domain.Item) bool { return !a.skips(it, book) })
	target := first
	if first < 0 {
		target = len(c.rows) - 1
	}
	id := c.rows[target].ID
	if c.anchor.placed && !c.anchor.following {
		c.anchor.item = id
		return
	}
	if c.anchor.placed && c.anchor.item == id && !resized {
		return
	}
	follows := a.when == domain.AutoScrollFollow
	c.anchor = scrollAnchor{placed: true, follows: follows, following: follows, item: id, logged: follows}
	c.cursorID = id
	c.pinToTop(target, scrollMargin)
	a.log.Debug("card scrolled past finished items", "list_id", c.list.ID, "item_id", id, "skipped", target, "all_finished", first < 0)
}

func (a *autoScroller) logFollowing(c *card) {
	if c.anchor.following == c.anchor.logged {
		return
	}
	c.anchor.logged = c.anchor.following
	a.log.Debug("card following changed", "list_id", c.list.ID, "following", c.anchor.following, "selected_item_id", c.cursorID)
}
