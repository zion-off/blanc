package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/domain"
)

// viewCommands is what the user's actions do in the layout on screen.
type viewCommands interface {
	allows(kind actionKind) bool
	hide(a action) tea.Cmd
	undoHide() tea.Cmd
	choose()
	chooseStatuses()
	moveSideways(delta int) tea.Cmd
	toggleDetail(a action) tea.Cmd
	toggleInspector() tea.Cmd
	scrollColumns(dir int)
	// interrupted tells the layout the user has moved on from a change it
	// was waiting for.
	interrupted()
	back()
	titleSubject() string
	searched(cd *card)
	metaUnavailable() string
	openRow(t hitTarget, do func(actionKind) tea.Cmd) tea.Cmd
	// dropSlot is where a lifted item sits among the rows under the pointer.
	dropSlot(d dragState, from int) int
	drop(l lift) tea.Cmd
}

// commands is the one place that picks the commands of the layout.
func (c *controller) commands() viewCommands {
	if c.ws.board != nil {
		return boardCommands{c, c.ws.board}
	}
	return gridCommands{c}
}

type gridCommands struct{ c *controller }

func (g gridCommands) allows(actionKind) bool { return true }

func (g gridCommands) hide(a action) tea.Cmd {
	cd, ok := g.c.listCard(a)
	if !ok {
		return nil
	}
	if g.c.ws.hide(cd.list.ID) {
		g.c.log.Info("card hidden", "list_id", cd.list.ID)
		return g.c.notify(fmt.Sprintf("Hid “%s”. Press %s to undo.", cd.list.Name, g.c.keys.label(actUndoHide)), false)
	}
	return nil
}

func (g gridCommands) undoHide() tea.Cmd {
	e, ok := g.c.ws.takeHidden(false)
	if !ok {
		return g.c.notify("Nothing to undo.", false)
	}
	load := g.c.restoreList(e)
	g.c.ws.focus = cardOf(e.list)
	g.c.ws.revealFocus = true
	return tea.Batch(load, g.c.notify("Restored the card.", false))
}

// restoreList shows a hidden list again and reads it.
func (c *controller) restoreList(e hideEntry) tea.Cmd {
	c.ws.restore(e)
	c.log.Info("list restored", "list_id", e.list)
	return c.loadNewlyShown(e.list)
}

func (g gridCommands) choose() { g.c.openListChooser() }

func (g gridCommands) chooseStatuses() {
	g.c.log.Debug("statuses not chosen; the grid has no columns")
}

// openListChooser picks the lists both layouts show.
func (c *controller) openListChooser() {
	entries := make([]chooserEntry, len(c.ws.lists))
	for i, l := range c.ws.lists {
		id := l.ID
		entries[i] = listEntry(l)
		entries[i].shown = func() bool { return c.ws.isShown(id) }
		entries[i].toggle = func() tea.Cmd { return c.toggleList(id) }
	}
	c.ov.modals.push(newChooserModal(c.th.dialog(), "Lists shown", listChooser{c}, entries))
}

type listChooser struct{ c *controller }

func (h listChooser) showAll() tea.Cmd {
	added := h.c.ws.showAll()
	h.c.log.Info("all lists shown", "added", len(added))
	return h.c.loadNewlyShown(added...)
}

func (h listChooser) hideAll() tea.Cmd {
	h.c.ws.hideAll()
	h.c.log.Info("all lists hidden")
	return nil
}

func (h listChooser) counts() (int, int) { return h.c.ws.counts() }

func (g gridCommands) moveSideways(delta int) tea.Cmd {
	if g.c.ws.moveCard(g.c.ws.focus.list(), delta) {
		g.c.ws.revealFocus = true
	}
	return nil
}

func (g gridCommands) scrollColumns(int) {}

func (g gridCommands) interrupted() {}

func (g gridCommands) toggleInspector() tea.Cmd {
	switch {
	case g.c.ws.maxed != noCard:
		return g.c.notify("The maximized view always shows the inspector.", false)
	case !g.c.toggleSidePane():
		return g.c.notify("Widen the terminal to show the inspector.", false)
	}
	return nil
}

func (g gridCommands) toggleDetail(a action) tea.Cmd {
	cd, ok := g.c.listCard(a)
	if !ok {
		return nil
	}
	g.c.ws.maximize(cd.id)
	g.c.ws.revealFocus = true
	g.c.log.Info("maximize toggled", "list_id", cd.list.ID, "maximized", g.c.ws.maxed != noCard)
	return nil
}

func (g gridCommands) back() { g.c.ws.maxed = noCard }

func (g gridCommands) titleSubject() string {
	c := g.c
	if strings.TrimSpace(c.view.Name) != "" {
		return c.view.Name
	}
	if l, ok := c.ws.list(c.ws.maxed.list()); ok {
		return l.Name
	}
	if c.view.isAll() {
		return "all lists"
	}
	var names []string
	for _, id := range c.ws.viewLists {
		if l, ok := c.ws.list(id); ok {
			names = append(names, l.Name)
		}
	}
	return strings.Join(names, ", ")
}

func (g gridCommands) searched(*card) {}

func (g gridCommands) metaUnavailable() string {
	if g.c.ws.maxed != noCard || !g.c.ws.view().paneFits() {
		return "Widen the terminal to edit metadata."
	}
	return "Press " + g.c.keys.label(actToggleInspector) + " to open the inspector and edit metadata."
}

// openRow is a double click on a row: with the inspector shown it edits the
// title, and otherwise it maximizes the card of the row.
func (g gridCommands) openRow(t hitTarget, do func(actionKind) tea.Cmd) tea.Cmd {
	if g.c.ws.inspectorShown(t.card) {
		return do(actEditTitle)
	}
	g.c.log.Debug("card maximized from a row", "card_id", t.card, "item_id", t.item)
	return do(actMaximize)
}

func (g gridCommands) dropSlot(d dragState, _ int) int { return d.overIndex }

// drop saves where a lifted item was let go: another place in its list, or
// another list.
func (g gridCommands) drop(l lift) tea.Cmd {
	d := l.drag
	var rest []domain.Item
	if dest, ok := g.c.ws.cards[d.overCard.list()]; ok {
		rest = l.others(dest)
	}
	if d.overCard == d.card {
		if d.overIndex == l.from {
			return nil
		}
		return g.c.perform(action{Kind: actMoveTo, CardID: d.card, TargetID: d.item, Placement: placeAmong(rest, d.overIndex)})
	}
	at := domain.PlaceBottom()
	if d.overIndex < len(rest) {
		at = domain.PlaceBefore(rest[d.overIndex].ID)
	}
	return g.c.perform(action{Kind: actMoveToList, CardID: d.card, TargetID: d.item, DestID: d.overCard.list(), Placement: at})
}
