package tui

import (
	"fmt"
	"log/slog"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

type overlays struct {
	modals  *modalStack
	popover *statusPopover
	peek    *itemPeek
	field   *newListField
	editor  *inlineEditor
}

// busy reports whether someone is working in a dialog, popover, peek or
// editor.
func (o *overlays) busy() bool { return o.modals.open() || o.popped() || o.editor.active() }

func (o *overlays) popped() bool { return o.popover != nil || o.peek != nil }

type controller struct {
	th    *theme
	ws    *workspace
	ov    *overlays
	ops   *operations
	loads *loader
	toast *toaster
	hits  *hitMap
	sched *reloadScheduler
	keys  *keymap
	view  ViewSpec
	size  func() (w, h int)
	now   func() time.Time
	log   *slog.Logger
	jump  jumpMemory

	suggest   *suggester
	activity  *activityClock
	autoHide  *autoHider
	inspector *inspectorMemory
	actions   *actionRunner

	digitAt time.Time

	catalog statusCatalog
	booted  bool
}

type jumpMemory struct {
	from cardID
	at   time.Time
	live bool
}

const jumpUndoWindow = 300 * time.Millisecond

func (c *controller) notify(text string, isErr bool) tea.Cmd { return c.toast.show(text, isErr) }

func (c *controller) marking(k markKey) *operations {
	return c.ops.by(pendingMark{board: c.ws.marks, key: k})
}

func (c *controller) card(a action) (*card, bool) {
	if a.CardID != 0 {
		cd, ok := c.ws.cardAt(a.CardID)
		return cd, ok
	}
	cd := c.ws.focused()
	return cd, cd != nil
}

func (c *controller) perform(a action) tea.Cmd {
	if a.Kind == actNone {
		return nil
	}
	c.log.Debug("action", "action", kindName(a.Kind), "count", a.Count, "card_id", a.CardID, "target_id", a.TargetID)
	if c.ws.feedOpen() && !feedActions[a.Kind] {
		c.log.Debug("action ignored on the feed", "action", kindName(a.Kind))
		return nil
	}
	if cmd, handled := c.performCards(a); handled {
		return cmd
	}
	if cmd, handled := c.performLists(a); handled {
		return cmd
	}
	return c.performItems(a)
}

func (c *controller) performCards(a action) (tea.Cmd, bool) {
	switch a.Kind {
	case actQuit:
		c.log.Info("quit requested")
		return tea.Quit, true
	case actHelp:
		w, h := c.size()
		c.ov.modals.push(newHelpModal(c.th, c.keys.helpSections(), h-6, w))
		return nil, true
	case actReload:
		return c.reloadAll(), true
	case actFocusNext:
		return c.focusStep(1), true
	case actFocusPrev:
		return c.focusStep(-1), true
	case actJumpCard:
		return c.jumpTo(a.Count), true
	case actFocusCard:
		c.ws.setFocus(a.CardID)
		c.ws.revealFocus = true
		return nil, true
	case actMaximize:
		return c.maximize(a), true
	case actFeed:
		return c.toggleFeed(), true
	case actBack:
		if c.ws.feedOpen() {
			c.closeFeed()
			return nil, true
		}
		c.ws.maxed = 0
		return nil, true
	case actTab:
		c.ws.setFocus(a.CardID)
		c.ws.revealFocus = true
		return nil, true
	case actHideCard:
		return c.hide(a), true
	case actUndoHide:
		return c.undoHide(), true
	case actToggleAutoHide:
		return c.toggleAutoHide(a), true
	case actChooseLists:
		c.openChooser()
		return nil, true
	case actMoveCardLeft:
		return c.moveCard(-1), true
	case actMoveCardRight:
		return c.moveCard(1), true
	case actToggleChip:
		return c.toggleChip(a.CardID.list()), true
	case actShowAll:
		return c.showAll(), true
	case actHideAll:
		c.ws.hideAll()
		return nil, true
	case actClearFilter:
		return c.escape(), true
	}
	return nil, false
}

func (c *controller) focusStep(delta int) tea.Cmd {
	if c.ws.focusStep(delta) {
		c.ws.revealFocus = true
		c.log.Debug("card focused", "list_id", c.ws.focus)
	}
	return nil
}

func (c *controller) jumpTo(n int) tea.Cmd {
	prev := c.ws.focus
	if c.ws.focusNumber(n) {
		c.ws.revealFocus = true
		c.jump = jumpMemory{from: prev, at: c.now(), live: true}
	}
	return nil
}

func (c *controller) digit(r *resolver, n int) {
	now := c.now()
	if r.count > 0 && now.Sub(c.digitAt) > jumpUndoWindow {
		r.reset()
	}
	c.digitAt = now
	if r.count > 0 {
		c.undoJump()
		return
	}
	c.jumpTo(n)
}

func (c *controller) undoJump() {
	if c.jump.live && c.now().Sub(c.jump.at) <= jumpUndoWindow {
		c.ws.setFocus(c.jump.from)
		c.ws.revealFocus = true
	}
	c.jump = jumpMemory{}
}

func (c *controller) maximize(a action) tea.Cmd {
	cd, ok := c.card(a)
	if !ok {
		return nil
	}
	c.ws.maximize(cd.id)
	c.ws.revealFocus = true
	c.log.Info("maximize toggled", "list_id", cd.list.ID, "maximized", c.ws.maxed != 0)
	return nil
}

func (c *controller) hide(a action) tea.Cmd {
	cd, ok := c.card(a)
	if !ok {
		return nil
	}
	if c.ws.hide(cd.list.ID) {
		c.log.Info("card hidden", "list_id", cd.list.ID)
		return c.notify(fmt.Sprintf("Hid “%s”. Press %s to undo.", cd.list.Name, c.keys.label(actUndoHide)), false)
	}
	return nil
}

func (c *controller) undoHide() tea.Cmd {
	id, ok := c.ws.undoHide()
	if !ok {
		return c.notify("Nothing to undo.", false)
	}
	c.ws.revealFocus = true
	return tea.Batch(c.loadNewlyShown(id), c.notify("Restored the card.", false))
}

func (c *controller) moveCard(delta int) tea.Cmd {
	if c.ws.moveCard(c.ws.focus.list(), delta) {
		c.ws.revealFocus = true
	}
	return nil
}

func (c *controller) toggleChip(id int64) tea.Cmd {
	on := !c.ws.isShown(id)
	if !c.ws.setShown(id, on) {
		return nil
	}
	c.log.Info("list visibility toggled", "list_id", id, "shown", on)
	if on {
		c.ws.setFocus(cardOf(id))
		c.ws.revealFocus = true
		return c.loadNewlyShown(id)
	}
	return nil
}

func (c *controller) showAll() tea.Cmd {
	added := c.ws.showAll()
	c.log.Info("all lists shown", "added", len(added))
	return c.loadNewlyShown(added...)
}

func (c *controller) loadNewlyShown(ids ...int64) tea.Cmd {
	var need []int64
	for _, id := range ids {
		if _, ok := c.ws.cards[id]; ok {
			need = append(need, id)
		}
	}
	if len(need) == 0 {
		return nil
	}
	return c.reload(plan(false, need...))
}

func (c *controller) escape() tea.Cmd {
	if cd := c.ws.focused(); cd != nil && cd.filterActive() {
		c.dropFilter(cd)
		return nil
	}
	if c.ws.feedOpen() {
		c.closeFeed()
		return nil
	}
	if c.ws.maxed != 0 {
		c.ws.maxed = 0
	}
	return nil
}

func (c *controller) openChooser() {
	snapshot := append([]domain.ListSummary(nil), c.ws.lists...)
	c.ov.modals.push(newChooserModal(c.th.dialog(), chooser{c}, snapshot))
}

type chooser struct{ c *controller }

func (h chooser) isShown(id int64) bool { return h.c.ws.isShown(id) }

func (h chooser) toggle(id int64) tea.Cmd { return h.c.toggleChip(id) }

func (h chooser) showAll() tea.Cmd { return h.c.showAll() }

func (h chooser) hideAll() tea.Cmd {
	h.c.ws.hideAll()
	return nil
}

func (h chooser) counts() (int, int) { return h.c.ws.counts() }

func (c *controller) performLists(a action) (tea.Cmd, bool) {
	switch a.Kind {
	case actNewList:
		c.ws.maxed = 0
		return c.ov.field.open(), true
	case actRenameList:
		return c.promptRenameList(a), true
	case actAssignList:
		return c.promptAssignList(a), true
	case actDeleteList:
		return c.promptDeleteList(a), true
	case actArchiveList:
		return c.archive(a), true
	case actShowArchived:
		c.openArchived()
		return nil, true
	case actListActions:
		return c.openListActions(a), true
	}
	return nil, false
}

func (c *controller) submitNewList() tea.Cmd {
	name := c.ov.field.value()
	if err := validateListName(name, c.ws.lists, c.ws.archived); err != nil {
		c.log.Debug("new list rejected", "name", name, "error", err)
		return c.notify(err.Error(), true)
	}
	return c.ops.by(c.ov.field.save).createList(name)
}

func (c *controller) promptRenameList(a action) tea.Cmd {
	cd, ok := c.card(a)
	if !ok {
		return c.notify("No list focused.", true)
	}
	list := cd.list
	c.ov.modals.push(newInputModal(c.th.dialog(), inputSpec{title: "Rename list", hint: "New name", initial: list.Name}, func(save *saveState, name string) tea.Cmd {
		return c.ops.by(save).renameList(list.ID, name)
	}))
	return nil
}

func (c *controller) promptAssignList(a action) tea.Cmd {
	cd, ok := c.card(a)
	if !ok {
		return c.notify("No list focused.", true)
	}
	list := cd.list
	return c.promptAssignee("Assign list", app.ListSubject(list.List), func(save *saveState, who string) tea.Cmd {
		return c.ops.by(save).assignList(list.ID, who)
	})
}

func (c *controller) promptDeleteList(a action) tea.Cmd {
	cd, ok := c.card(a)
	if !ok {
		return c.notify("No list focused.", true)
	}
	c.confirmDeleteList(cd.list)
	return nil
}

func (c *controller) confirmDeleteList(list domain.ListSummary) {
	message := fmt.Sprintf("Delete the list “%s” and its %d items? This cannot be undone.", list.Name, list.Total())
	c.ov.modals.push(newConfirmModal(c.th.dialog(), confirmSpec{title: "Delete list", message: message, confirm: "Delete"}, c.log, func(save *saveState) tea.Cmd {
		return c.ops.by(save).deleteList(list.ID)
	}))
}

func (c *controller) archive(a action) tea.Cmd {
	cd, ok := c.card(a)
	if !ok {
		return c.notify("No list focused.", true)
	}
	c.log.Info("archiving list", "list_id", cd.list.ID)
	return c.marking(listMark(cd.list.ID)).archiveList(cd.list.ID, cd.list.Name)
}

func (c *controller) openArchived() {
	c.ov.modals.push(newArchivedModal(c.th.dialog(), archivedLists{c}, c.size))
}

type archivedLists struct{ c *controller }

func (h archivedLists) archived() []domain.ListSummary { return h.c.ws.archived }

func (h archivedLists) restore(list domain.ListSummary) tea.Cmd {
	h.c.log.Info("restoring list", "list_id", list.ID)
	return h.c.marking(listMark(list.ID)).unarchiveList(list.ID, list.Name)
}

func (h archivedLists) marked(list domain.ListSummary) bool {
	return h.c.ws.marks.shown(listMark(list.ID))
}

func (h archivedLists) remove(list domain.ListSummary) { h.c.confirmDeleteList(list) }

func (c *controller) windowTitle() string {
	if subject := c.titleSubject(); subject != "" {
		return "blanc — " + subject
	}
	return "blanc"
}

func (c *controller) titleSubject() string {
	if c.ws.feedOpen() {
		return strings.ToLower(feedName)
	}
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
