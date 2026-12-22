package tui

import (
	"cmp"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/domain"
)

const feedName = "Feed"

// feedCard has no header and nothing to add to, and names the list of each
// item above its title.
var feedTraits = cardTraits{captionRows: 1}

// feedState is the open feed: a card of the items of every list, and what
// was focused and maximized before it opened.
type feedState struct {
	card         *card
	focus, maxed cardID
}

func (w *workspace) feedOpen() bool { return w.feed != nil }

// cardAt finds the card drawn under an id: a list's card or the feed. An
// item on the feed belongs to the list its record names, not to the card.
func (w *workspace) cardAt(id cardID) (*card, bool) {
	if id == feedID && w.feed != nil {
		return w.feed.card, true
	}
	cd, ok := w.cards[id.list()]
	return cd, ok
}

// wants reports whether the view needs the rows of a list: it shows the
// list, or the feed is open.
func (w *workspace) wants(id int64) bool {
	if w.isShown(id) {
		return true
	}
	_, ok := w.list(id)
	return ok && w.feedOpen()
}

func (w *workspace) wanted() []int64 {
	if !w.feedOpen() {
		return slices.Clone(w.shown)
	}
	ids := make([]int64, len(w.lists))
	for i, l := range w.lists {
		ids[i] = l.ID
	}
	return ids
}

// openFeed opens the feed and returns the lists to read for it. The rows
// of a hidden list were not kept current, so they are not shown until read.
func (w *workspace) openFeed() (unread []int64) {
	card := newCard(domain.ListSummary{List: domain.List{Name: feedName}}, w.th)
	card.id, card.traits = feedID, feedTraits
	w.feed = &feedState{card: card, focus: w.focus, maxed: w.maxed}
	w.focus, w.maxed = feedID, feedID
	for _, l := range w.lists {
		if w.isShown(l.ID) {
			continue
		}
		if cd, ok := w.cards[l.ID]; ok {
			cd.loaded = false
		}
		unread = append(unread, l.ID)
	}
	w.syncCards()
	return unread
}

func (w *workspace) closeFeed() {
	w.focus, w.maxed = w.feed.focus, w.feed.maxed
	w.feed = nil
	w.fixFocus()
}

// syncFeed gathers the rows of the feed from the lists' cards. The feed is
// loaded once no read it waits for is left: a failed read does not hold it.
func (w *workspace) syncFeed() {
	if !w.feedOpen() {
		return
	}
	var rows []domain.Item
	loaded := true
	for _, l := range w.lists {
		cd, ok := w.cards[l.ID]
		if !ok || !cd.loaded {
			loaded = loaded && ok && !cd.reads.pending()
			continue
		}
		rows = append(rows, cd.all...)
	}
	slices.SortFunc(rows, newestFirst)
	w.feed.card.gather(rows, loaded)
}

func newestFirst(a, b domain.Item) int {
	return cmp.Or(b.UpdatedAt.Compare(a.UpdatedAt), cmp.Compare(b.ID, a.ID))
}

func sameRecord(a, b domain.Item) bool {
	return a.ID == b.ID && a.ListID == b.ListID && a.UpdatedAt.Equal(b.UpdatedAt)
}

// gather takes rows collected from other cards. Unchanged rows are left
// alone, so a frame does not scroll the card back to its cursor. While the
// lists are first read, a cursor nobody moved stays on the newest item.
func (c *card) gather(rows []domain.Item, loaded bool) {
	loaded = loaded || c.loaded
	if loaded == c.loaded && slices.EqualFunc(c.all, rows, sameRecord) {
		return
	}
	if !c.loaded && c.index() == 0 && c.vp.offset == 0 {
		c.cursorID = 0
	}
	c.all, c.loaded = rows, loaded
	c.refilter()
}

var feedActions = map[actionKind]bool{
	actQuit: true, actHelp: true, actReload: true, actFeed: true, actBack: true, actClearFilter: true,
	actFocusCard: true, actSelectItem: true, actFilter: true, actPeek: true, actItemActions: true,
	actDown: true, actUp: true, actTop: true, actBottom: true, actHalfPageDown: true, actHalfPageUp: true,
	actToggle: true, actEditTitle: true, actEditNotes: true, actEditMeta: true, actAssign: true,
	actStatus: true, actDelete: true, actMoveToList: true,
}

func (c *controller) toggleFeed() tea.Cmd {
	if c.ws.feedOpen() {
		c.closeFeed()
		return nil
	}
	if !c.booted {
		c.log.Debug("feed not opened; the first load is not in")
		return nil
	}
	c.ov.field.close()
	unread := c.ws.openFeed()
	c.log.Info("feed opened", "lists", len(c.ws.lists), "unread", len(unread))
	return c.reload(plan(false, unread...))
}

func (c *controller) closeFeed() {
	c.ws.closeFeed()
	c.ws.revealFocus = true
	c.log.Info("feed closed", "focus", c.ws.focus, "maximized", c.ws.maxed)
}

// targetOf names the item a hit on a card points at, in the item's own list.
func (c *controller) targetOf(t hitTarget) editTarget {
	if cd, ok := c.ws.cardAt(t.card); ok {
		if it, found := cd.holds(t.item); found {
			return editTarget{it.ListID, it.ID}
		}
	}
	return editTarget{t.card.list(), t.item}
}
