package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/domain"
)

var boardActions = map[actionKind]bool{
	actQuit: true, actHelp: true, actReload: true, actBoard: true, actBack: true, actClearFilter: true,
	actFocusCard: true, actFocusNext: true, actFocusPrev: true, actMoveCardLeft: true, actMoveCardRight: true,
	actSelectItem: true, actFilter: true, actPeek: true, actItemActions: true,
	actDown: true, actUp: true, actTop: true, actBottom: true, actHalfPageDown: true, actHalfPageUp: true,
	actToggle: true, actEditTitle: true, actEditNotes: true, actEditMeta: true, actAssign: true,
	actStatus: true, actDelete: true, actMoveToList: true, actMaximize: true, actScrollColumns: true, actToggleInspector: true, actChooseStatuses: true,
	actHideCard: true, actUndoHide: true, actChooseLists: true,
}

type boardCommands struct {
	c *controller
	b *boardView
}

func (m boardCommands) allows(kind actionKind) bool { return boardActions[kind] }

func (c *controller) toggleBoard() tea.Cmd {
	if c.ws.board != nil {
		c.closeBoard()
		return nil
	}
	if !c.booted {
		c.log.Debug("board not opened; the first load is not in")
		return nil
	}
	c.showBoard()
	c.layout.rememberBoard(true)
	return nil
}

func (c *controller) showBoard() {
	c.ov.field.close()
	c.ws.openBoard()
	c.ws.board.sync(0)
	c.ws.revealFocus = true
	c.log.Info("board opened", "lists", len(c.ws.shown), "columns", len(c.ws.board.columns))
}

func (c *controller) closeBoard() {
	c.ws.closeBoard()
	c.ws.revealFocus = true
	c.layout.rememberBoard(false)
	c.log.Info("board closed", "focus", c.ws.focus, "maximized", c.ws.maxed)
}

// setColumns shows or hides the columns of statuses, saving the change once.
func (m boardCommands) setColumns(keys []string, shown bool) bool {
	changed := m.c.ws.boardPrefs.setShown(keys, shown)
	if len(changed) == 0 {
		return false
	}
	if !shown {
		for _, key := range changed {
			m.c.ws.undo = append(m.c.ws.undo, hideEntry{status: key})
		}
	}
	m.c.columns.remember(changed, !shown)
	m.b.sync(m.c.ov.editor.item())
	m.c.log.Info("column visibility toggled", "statuses", changed, "shown", shown)
	return true
}

// toggleColumn hides a shown column, or shows a hidden one and focuses it.
func (m boardCommands) toggleColumn(key string) tea.Cmd {
	if !m.b.has(key) {
		m.c.log.Debug("column not toggled; the status is gone", "status", key)
		return nil
	}
	hidden := m.c.ws.boardPrefs.hidden[key]
	if m.setColumns([]string{key}, hidden) && hidden {
		m.b.focusStatus(key)
	}
	return nil
}

func (m boardCommands) hide(action) tea.Cmd {
	column, ok := m.b.column(m.c.ws.focus)
	if !ok || !m.setColumns([]string{column.status}, false) {
		return nil
	}
	name := m.c.ws.statuses.get(column.status).Name
	return m.c.notify(fmt.Sprintf("Hid “%s”. Press %s to undo.", name, m.c.keys.label(actUndoHide)), false)
}

// undoHide brings back what was hidden last, a column or a list.
func (m boardCommands) undoHide() tea.Cmd {
	e, ok := m.c.ws.takeHidden(true)
	switch {
	case !ok:
		return m.c.notify("Nothing to undo.", false)
	case e.status == "":
		return tea.Batch(m.c.restoreList(e), m.c.notify("Restored the list.", false))
	}
	if m.setColumns([]string{e.status}, true) {
		m.b.focusStatus(e.status)
	}
	return m.c.notify("Restored the column.", false)
}

func (m boardCommands) showAll() tea.Cmd {
	m.setColumns(m.b.keys(), true)
	return nil
}

func (m boardCommands) hideAll() tea.Cmd {
	m.setColumns(m.b.keys(), false)
	return nil
}

func (m boardCommands) choose() { m.c.openListChooser() }

func (m boardCommands) chooseStatuses() {
	entries := make([]chooserEntry, len(m.b.tally))
	for i, t := range m.b.tally {
		key := t.key
		entries[i] = chooserEntry{
			name:   m.c.ws.statuses.get(key).Name,
			meta:   itoa(t.items),
			shown:  func() bool { return !m.c.ws.boardPrefs.hidden[key] },
			toggle: func() tea.Cmd { return m.toggleColumn(key) },
		}
	}
	m.c.ov.modals.push(newChooserModal(m.c.th.dialog(), "Columns on the board", m, entries))
}

func (m boardCommands) counts() (int, int) { return m.b.shownStatuses() }

// moveSideways moves the selected item of a column to the status beside it.
func (m boardCommands) moveSideways(delta int) tea.Cmd {
	i := m.b.columnIndex(m.c.ws.focus)
	j := i + delta
	if i < 0 || j < 0 || j >= len(m.b.columns) {
		return nil
	}
	it, ok := m.b.columns[i].selected()
	if !ok {
		return m.c.notify("No item selected.", true)
	}
	return m.moveTo(it, m.b.columns[j])
}

func (m boardCommands) moveTo(it domain.Item, to *card) tea.Cmd {
	m.b.follow = followedItem{item: it.ID, status: to.status}
	m.c.log.Info("moving item on the board", "item_id", it.ID, "list_id", it.ListID, "from_status", it.Status, "to_status", to.status)
	return m.c.setStatus(it, to.status)
}

func (m boardCommands) scrollColumns(dir int) {
	if m.b.revealColumn(dir) {
		m.c.log.Debug("board scrolled", "direction", dir, "focus", m.c.ws.focus)
	}
}

func (m boardCommands) interrupted() { m.b.follow = followedItem{} }

func (m boardCommands) toggleInspector() tea.Cmd {
	if !m.c.toggleSidePane() {
		return m.c.notify("Widen the terminal to show the inspector.", false)
	}
	return nil
}

// toggleDetail is the inspector: a column does not maximize.
func (m boardCommands) toggleDetail(action) tea.Cmd { return m.toggleInspector() }

func (m boardCommands) back() { m.c.closeBoard() }

func (m boardCommands) titleSubject() string { return strings.ToLower(boardName) }

func (m boardCommands) searched(cd *card) { m.b.shareSearch(cd) }

func (m boardCommands) metaUnavailable() string {
	if !m.c.ws.view().paneFits() {
		return "Widen the terminal to edit metadata on the board."
	}
	return "Press " + m.c.keys.label(actToggleInspector) + " to open the inspector and edit metadata."
}

// openRow is a double click on a row: it opens the inspector, then edits the
// title. With no room for an inspector it shows the details.
func (m boardCommands) openRow(t hitTarget, do func(actionKind) tea.Cmd) tea.Cmd {
	switch {
	case m.b.inspectorShown(t.card):
		return do(actEditTitle)
	case m.c.ws.view().paneFits():
		return do(actMaximize)
	}
	return do(actPeek)
}

// dropSlot keeps a lifted item in its own place in its column, and in another
// column at the first row on screen, so the slot is always visible.
func (m boardCommands) dropSlot(d dragState, from int) int {
	if d.overCard != d.card {
		if to, ok := m.b.column(d.overCard); ok {
			return firstRowOnScreen(to)
		}
	}
	return from
}

func firstRowOnScreen(cd *card) int {
	if len(cd.rows) == 0 {
		return 0
	}
	stack := cd.metrics().stack(cd.rows)
	i := stack.at(cd.vp.offset)
	if stack.top(i) < cd.vp.offset {
		i++
	}
	return i
}

// drop sets the status of an item let go on another column.
func (m boardCommands) drop(l lift) tea.Cmd {
	to, ok := m.b.column(l.drag.overCard)
	if !ok || l.drag.overCard == l.drag.card {
		return nil
	}
	return m.moveTo(l.held, to)
}
