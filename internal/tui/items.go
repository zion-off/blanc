package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

func (c *controller) item(a action) (*card, domain.Item, bool) {
	cd, ok := c.card(a)
	if !ok {
		return nil, domain.Item{}, false
	}
	if a.TargetID != 0 {
		it, found := cd.find(a.TargetID)
		return cd, it, found
	}
	it, found := cd.selected()
	return cd, it, found
}

func (c *controller) withItem(a action, fn func(cd *card, it domain.Item) tea.Cmd) tea.Cmd {
	cd, it, ok := c.item(a)
	if !ok {
		return c.notify("No item selected.", true)
	}
	return fn(cd, it)
}

func (c *controller) performItems(a action) tea.Cmd {
	if isNavigation(a.Kind) {
		if cd, ok := c.card(a); ok {
			cd.navigate(a)
		}
		return nil
	}
	switch a.Kind {
	case actSelectItem:
		return c.selectItem(a)
	case actToggle:
		return c.withItem(a, func(cd *card, it domain.Item) tea.Cmd { return c.marking(rowMark(it.ID)).toggle(it.ListID, it.ID) })
	case actAddBelow, actAddAbove, actAddEnd:
		return c.promptNewItem(a)
	case actEditTitle:
		return c.promptEditTitle(a)
	case actEditNotes:
		return c.promptEditNotes(a)
	case actEditMeta:
		return c.promptEditMeta(a)
	case actAssign:
		return c.promptAssign(a)
	case actDelete:
		return c.promptDelete(a)
	case actStatus:
		return c.openStatusPopover(a)
	case actMoveDown, actMoveUp:
		return c.reorderSelected(a)
	case actMoveTo:
		if cd, ok := c.card(a); ok {
			return c.reorder(cd, a.TargetID, a.Placement)
		}
		return nil
	case actMoveToList:
		return c.moveToList(a)
	case actFilter:
		return c.startFilter(a)
	case actItemActions:
		return c.openItemActions(a)
	case actPeek:
		return c.openPeek(a)
	}
	return nil
}

func (c *controller) selectItem(a action) tea.Cmd {
	cd, ok := c.card(a)
	if !ok {
		return nil
	}
	c.ws.setFocus(cd.id)
	cd.selectID(a.TargetID)
	return nil
}

func (c *controller) promptNewItem(a action) tea.Cmd {
	cd, ok := c.listCard(a)
	if !ok {
		return c.notify("Create a list first.", true)
	}
	listID, at := cd.list.ID, domain.PlaceBottom()
	if current, has := cd.selected(); has {
		switch a.Kind {
		case actAddBelow:
			at = domain.PlaceAfter(current.ID)
		case actAddAbove:
			at = domain.PlaceBefore(current.ID)
		}
	}
	c.ws.setFocus(cd.id)
	c.log.Debug("new item dialog opened", "list_id", listID, "placement", at.Kind)
	return c.itemFormDialog(cd.list.List, at)
}

func (c *controller) itemFormDialog(list domain.List, at domain.Placement) tea.Cmd {
	title := "New item in “" + truncate(list.Name, 28) + "”"
	dialog := newItemFormModal(c.th.dialog(), title, c.ws.statuses.list, func(save *saveState, draft domain.ItemDraft) tea.Cmd {
		return c.ops.by(save).addItem(list.ID, draft, at)
	}, c.log)
	read, stop := c.suggest.load(app.ListSubject(list), dialog.menu)
	dialog.closeHook = closeHook(stop)
	c.ov.modals.push(dialog)
	return read
}

func (c *controller) promptEditTitle(a action) tea.Cmd {
	return c.editField(a, fieldTitle, c.titleDialog)
}

func (c *controller) titleDialog(cd *card, it domain.Item) tea.Cmd {
	c.ov.modals.push(newInputModal(c.th.dialog(), inputSpec{title: "Edit title", initial: it.Title}, func(save *saveState, title string) tea.Cmd {
		return c.ops.by(save).setTitle(it.ListID, it.ID, title)
	}))
	return nil
}

func (c *controller) promptEditNotes(a action) tea.Cmd {
	return c.editField(a, fieldNotes, c.notesDialog)
}

func (c *controller) notesDialog(cd *card, it domain.Item) tea.Cmd {
	save := func(save *saveState, notes string) tea.Cmd { return c.ops.by(save).setNotes(it.ListID, it.ID, notes) }
	c.ov.modals.push(newNotesModal(c.th.dialog(), "Notes — "+truncate(it.Title, 40), it.Notes, save, c.confirmDiscard))
	return nil
}

func (c *controller) confirmDiscard(editor modal) {
	c.ov.modals.push(newConfirmModal(c.th.dialog(), confirmSpec{title: "Discard changes?", message: "The notes have unsaved changes. Discard them?", confirm: "Discard"}, c.log, func(*saveState) tea.Cmd {
		c.ov.modals.remove(editor)
		return nil
	}))
}

func (c *controller) promptAssign(a action) tea.Cmd {
	return c.editField(a, fieldAssignee, c.assignDialog)
}

func (c *controller) assignDialog(cd *card, it domain.Item) tea.Cmd {
	return c.promptAssignee("Assign item", app.ItemSubject(it), func(save *saveState, who string) tea.Cmd {
		return c.ops.by(save).setAssignee(it.ListID, it.ID, who)
	})
}

func (c *controller) promptDelete(a action) tea.Cmd {
	return c.withItem(a, func(cd *card, it domain.Item) tea.Cmd {
		c.ov.modals.push(newConfirmModal(c.th.dialog(), confirmSpec{title: "Delete item", message: "Delete “" + it.Title + "”?", confirm: "Delete"}, c.log, func(save *saveState) tea.Cmd {
			return c.ops.by(save).deleteItem(it.ListID, it.ID)
		}))
		return nil
	})
}

func (c *controller) reorderSelected(a action) tea.Cmd {
	cd, ok := c.card(a)
	if !ok {
		return nil
	}
	it, has := cd.selected()
	if !has {
		return nil
	}
	at, moved := cd.moveTarget(a.Kind == actMoveDown, a.Count)
	if !moved {
		return nil
	}
	return c.reorder(cd, it.ID, at)
}

func (c *controller) moveToList(a action) tea.Cmd {
	cd, it, ok := c.item(a)
	if !ok {
		return c.notify("No item selected.", true)
	}
	if a.DestID != 0 {
		return c.sendToList(c.marking(rowMark(it.ID)), listMove{from: cd, item: it, dest: a.DestID, at: a.Placement})
	}
	var targets []domain.ListSummary
	for _, l := range c.ws.lists {
		if l.ID != it.ListID {
			targets = append(targets, l)
		}
	}
	if len(targets) == 0 {
		return c.notify("There is no other list to move to.", true)
	}
	options := make([]pickerOption, len(targets))
	for i, l := range targets {
		options[i] = pickerOption{label: l.Name, glyph: "▸", color: c.th.accentText}
	}
	c.ov.modals.push(newPickerModal(c.th.dialog(), "Move “"+truncate(it.Title, 22)+"” to", options, 0, func(save *noticeSave, idx int) tea.Cmd {
		return c.sendToList(c.ops.by(save), listMove{from: cd, item: it, dest: targets[idx].ID, at: domain.PlaceBottom()})
	}))
	return nil
}

type listMove struct {
	from *card
	item domain.Item
	dest int64
	at   domain.Placement
}

func (c *controller) sendToList(ops *operations, m listMove) tea.Cmd {
	l, ok := c.ws.list(m.dest)
	if !ok || m.dest == m.item.ListID {
		return c.notify("Pick a different list.", true)
	}
	// A card of one list selects the neighbour. On a card that keeps the
	// item, such as a column, the selection stays with it.
	var next int64
	if m.from.list.ID == m.item.ListID {
		next = m.from.neighbourAfterRemoval(m.item.ID)
	}
	c.log.Info("moving item to list", "item_id", m.item.ID, "from_list", m.item.ListID, "to_list", m.dest)
	return ops.moveToList(m.item.ListID, m.dest, m.item.ID, m.at, l.Name, next)
}

func (c *controller) openStatusPopover(a action) tea.Cmd {
	return c.withItem(a, func(cd *card, it domain.Item) tea.Cmd {
		anchor, ok := c.hits.find(hitRowStatus, cd.id, it.ID)
		if !ok {
			c.log.Debug("status popover not opened; the item is off screen", "card_id", cd.id, "item_id", it.ID)
			return c.notify("The item is not visible.", true)
		}
		c.ws.setFocus(cd.id)
		cd.selectID(it.ID)
		c.ov.popover = newStatusPopover(c.th, cd.id, it, c.ws.statuses.list, hitRowStatus, anchor)
		return nil
	})
}

func (c *controller) openPeek(a action) tea.Cmd {
	return c.withItem(a, func(cd *card, it domain.Item) tea.Cmd {
		anchor, ok := c.hits.find(hitRow, cd.id, it.ID)
		if !ok {
			c.log.Debug("item peek not opened; the item is off screen", "card_id", cd.id, "item_id", it.ID)
			return c.notify("The item is not visible.", true)
		}
		c.ws.setFocus(cd.id)
		cd.selectID(it.ID)
		c.ov.peek = newItemPeek(c.th, cd.id, it.ID, anchor)
		c.log.Debug("item peek opened", "card_id", cd.id, "item_id", it.ID)
		return nil
	})
}

func (c *controller) dismissPeek(why string) {
	c.ov.peek = nil
	c.log.Debug("item peek closed", "by", why)
}

func (c *controller) pickStatus(p *statusPopover, idx int) tea.Cmd {
	cd, ok := c.ws.cardAt(p.card)
	if !ok {
		return nil
	}
	it, found := cd.holds(p.itemID)
	if !found {
		c.log.Debug("status not set; the item is gone", "card_id", p.card, "item_id", p.itemID)
		return nil
	}
	if idx >= len(p.statuses) {
		return c.promptNewStatus(it.ListID, p.itemID)
	}
	key := p.statuses[idx].Key
	if key == p.current {
		return nil
	}
	return c.setStatus(it, key)
}

func (c *controller) promptNewStatus(listID, itemID int64) tea.Cmd {
	c.ov.modals.push(newInputModal(c.th.dialog(), inputSpec{title: "New status", hint: "Name, e.g. In review"}, func(_ *saveState, name string) tea.Cmd {
		return c.promptStatusCategory(listID, itemID, name)
	}))
	return nil
}

func (c *controller) promptStatusCategory(listID, itemID int64, name string) tea.Cmd {
	categories := []struct {
		label string
		value domain.Category
	}{
		{"Open — not started", domain.CategoryOpen},
		{"Active — in progress", domain.CategoryActive},
		{"Closed — finished", domain.CategoryClosed},
	}
	options := make([]pickerOption, len(categories))
	for i, cat := range categories {
		fg := c.th.open
		switch cat.value {
		case domain.CategoryActive:
			fg = c.th.prog
		case domain.CategoryClosed:
			fg = c.th.closed
		}
		options[i] = pickerOption{label: cat.label, glyph: "●", color: fg}
	}
	c.ov.modals.push(newPickerModal(c.th.dialog(), "Category of “"+truncate(name, 20)+"”", options, 0, func(save *noticeSave, idx int) tea.Cmd {
		return c.ops.by(save).addStatusAndApply(listID, itemID, name, categories[idx].value)
	}))
	return nil
}

func (c *controller) startFilter(a action) tea.Cmd {
	cd, ok := c.card(a)
	if !ok {
		return nil
	}
	c.ws.setFocus(cd.id)
	return cd.startFilter()
}

func (c *controller) filterKey(cd *card, msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "enter":
		cd.stopFilterEdit()
		c.applyFilter(cd)
		return nil
	case "esc", "ctrl+c":
		c.dropFilter(cd)
		return nil
	}
	return c.typed(cd, msg)
}

func (c *controller) filterPaste(cd *card, msg tea.PasteMsg) tea.Cmd { return c.typed(cd, msg) }

// typed narrows the rows as the search is typed. The card holds every item
// of its list, so the search reads nothing.
func (c *controller) typed(cd *card, msg tea.Msg) tea.Cmd {
	input := cd.editFilter(msg)
	c.applyFilter(cd)
	return input
}

func (c *controller) applyFilter(cd *card) {
	if cd.commitFilter() {
		c.commands().searched(cd)
		c.log.Debug("filter applied", "card_id", cd.id, "text", cd.query, "matches", len(cd.rows))
	}
}

func (c *controller) dropFilter(cd *card) {
	if cd.clearFilter() {
		c.commands().searched(cd)
		c.log.Debug("filter cleared", "card_id", cd.id)
	}
}

func (c *controller) openInspectorStatus(t hitTarget, anchor rect) tea.Cmd {
	cd, ok := c.ws.cardAt(t.card)
	if !ok {
		return nil
	}
	it, found := cd.find(t.item)
	if !found {
		return nil
	}
	c.ov.popover = newStatusPopover(c.th, cd.id, it, c.ws.statuses.list, hitInspectorStatus, anchor)
	return nil
}

func (c *controller) setStatus(it domain.Item, key string) tea.Cmd {
	if key == it.Status {
		return nil
	}
	return c.marking(rowMark(it.ID)).patchItem("set status", it.ListID, it.ID, domain.ItemPatch{Status: &key})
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
