package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/domain"
)

const filterDebounce = 150 * time.Millisecond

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
		return c.withItem(a, func(cd *card, it domain.Item) tea.Cmd { return c.ops.toggle(cd.list.ID, it.ID) })
	case actAddBelow, actAddAbove, actAddEnd:
		return c.promptNewItem(a)
	case actEditTitle:
		return c.promptEditTitle(a)
	case actEditNotes:
		return c.promptEditNotes(a)
	case actAssign:
		return c.promptAssign(a)
	case actDelete:
		return c.promptDelete(a)
	case actStatus:
		return c.openStatusPopover(a)
	case actMoveDown, actMoveUp:
		return c.reorderSelected(a)
	case actMoveTo:
		return c.ops.move(a.ListID, a.TargetID, a.Placement)
	case actMoveToList:
		return c.moveToList(a)
	case actFilter:
		return c.startFilter(a)
	}
	return nil
}

func (c *controller) selectItem(a action) tea.Cmd {
	cd, ok := c.card(a)
	if !ok {
		return nil
	}
	c.ws.setFocus(cd.list.ID)
	cd.selectID(a.TargetID)
	return nil
}

func (c *controller) promptNewItem(a action) tea.Cmd {
	cd, ok := c.card(a)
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
	c.ws.setFocus(listID)
	c.ov.modals.push(newInputModal(c.th, "New item in “"+truncate(cd.list.Name, 28)+"”", "Title of the item", "", false, func(title string) tea.Cmd {
		return c.ops.addItem(listID, title, at)
	}))
	return nil
}

func (c *controller) promptEditTitle(a action) tea.Cmd {
	return c.withItem(a, func(cd *card, it domain.Item) tea.Cmd {
		c.ov.modals.push(newInputModal(c.th, "Edit title", "Title of the item", it.Title, false, func(title string) tea.Cmd {
			return c.ops.patchItem("edit title", cd.list.ID, it.ID, domain.ItemPatch{Title: &title})
		}))
		return nil
	})
}

func (c *controller) promptEditNotes(a action) tea.Cmd {
	return c.withItem(a, func(cd *card, it domain.Item) tea.Cmd {
		save := func(notes string) tea.Cmd {
			return c.ops.patchItem("edit notes", cd.list.ID, it.ID, domain.ItemPatch{Notes: &notes})
		}
		c.ov.modals.push(newNotesModal(c.th, "Notes — "+truncate(it.Title, 40), it.Notes, save, c.confirmDiscard))
		return nil
	})
}

func (c *controller) confirmDiscard(editor modal) {
	c.ov.modals.push(newConfirmModal(c.th, "Discard changes?", "The notes have unsaved changes. Discard them?", "Discard", func() tea.Cmd {
		c.ov.modals.remove(editor)
		return nil
	}))
}

func (c *controller) promptAssign(a action) tea.Cmd {
	return c.withItem(a, func(cd *card, it domain.Item) tea.Cmd {
		c.ov.modals.push(newInputModal(c.th, "Assign item", "Assignee (empty to clear)", it.Assignee, true, func(who string) tea.Cmd {
			return c.ops.patchItem("assign item", cd.list.ID, it.ID, domain.ItemPatch{Assignee: &who})
		}))
		return nil
	})
}

func (c *controller) promptDelete(a action) tea.Cmd {
	return c.withItem(a, func(cd *card, it domain.Item) tea.Cmd {
		c.ov.modals.push(newConfirmModal(c.th, "Delete item", "Delete “"+it.Title+"”?", "Delete", func() tea.Cmd {
			return c.ops.deleteItem(cd.list.ID, it.ID)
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
	return c.ops.move(cd.list.ID, it.ID, at)
}

func (c *controller) moveToList(a action) tea.Cmd {
	cd, it, ok := c.item(a)
	if !ok {
		return c.notify("No item selected.", true)
	}
	if a.DestID != 0 {
		return c.sendToList(cd, it, a.DestID, a.Placement)
	}
	var targets []domain.ListSummary
	for _, l := range c.ws.lists {
		if l.ID != cd.list.ID {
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
	c.ov.modals.push(newPickerModal(c.th, "Move “"+truncate(it.Title, 22)+"” to", options, 0, func(idx int) tea.Cmd {
		return c.sendToList(cd, it, targets[idx].ID, domain.PlaceBottom())
	}))
	return nil
}

func (c *controller) sendToList(from *card, it domain.Item, dest int64, at domain.Placement) tea.Cmd {
	l, ok := c.ws.list(dest)
	if !ok || dest == from.list.ID {
		return c.notify("Pick a different list.", true)
	}
	next := from.neighbourAfterRemoval(it.ID)
	c.log.Info("moving item to list", "item_id", it.ID, "from_list", from.list.ID, "to_list", dest)
	return c.ops.moveToList(from.list.ID, dest, it.ID, at, l.Name, next)
}

func (c *controller) openStatusPopover(a action) tea.Cmd {
	return c.withItem(a, func(cd *card, it domain.Item) tea.Cmd {
		anchor, ok := c.statusAnchor(cd, it)
		if !ok {
			return c.notify("The item is not visible.", true)
		}
		c.ws.setFocus(cd.list.ID)
		cd.selectID(it.ID)
		c.ov.popover = newStatusPopover(c.th, cd.list.ID, it, c.ws.statuses.list, anchor)
		return nil
	})
}

func (c *controller) pickStatus(p *statusPopover, idx int) tea.Cmd {
	cd, ok := c.ws.cards[p.listID]
	if !ok {
		return nil
	}
	if idx >= len(p.statuses) {
		return c.promptNewStatus(cd.list.ID, p.itemID)
	}
	key := p.statuses[idx].Key
	if key == p.current {
		return nil
	}
	return c.ops.patchItem("set status", cd.list.ID, p.itemID, domain.ItemPatch{Status: &key})
}

func (c *controller) promptNewStatus(listID, itemID int64) tea.Cmd {
	c.ov.modals.push(newInputModal(c.th, "New status", "Name, e.g. In review", "", false, func(name string) tea.Cmd {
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
	c.ov.modals.push(newPickerModal(c.th, "Category of “"+truncate(name, 20)+"”", options, 0, func(idx int) tea.Cmd {
		return c.ops.addStatusAndApply(listID, itemID, name, categories[idx].value)
	}))
	return nil
}

func (c *controller) startFilter(a action) tea.Cmd {
	cd, ok := c.card(a)
	if !ok {
		return nil
	}
	c.ws.setFocus(cd.list.ID)
	return cd.startFilter()
}

func (c *controller) filterKey(cd *card, msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "enter":
		cd.stopFilterEdit()
		return c.applyFilter(cd)
	case "esc", "ctrl+c":
		return c.dropFilter(cd)
	}
	return c.typed(cd, msg)
}

func (c *controller) filterPaste(cd *card, msg tea.PasteMsg) tea.Cmd { return c.typed(cd, msg) }

func (c *controller) typed(cd *card, msg tea.Msg) tea.Cmd {
	input := cd.editFilter(msg)
	list, seq := cd.list.ID, cd.filterSeq
	tick := tea.Tick(filterDebounce, func(time.Time) tea.Msg { return filterTickMsg{list: list, seq: seq} })
	return tea.Batch(input, tick)
}

func (c *controller) onFilterTick(msg filterTickMsg) tea.Cmd {
	cd, ok := c.ws.cards[msg.list]
	if !ok || msg.seq != cd.filterSeq {
		return nil
	}
	return c.applyFilter(cd)
}

func (c *controller) applyFilter(cd *card) tea.Cmd {
	if !cd.commitFilter() {
		return nil
	}
	c.log.Debug("filter applied", "list_id", cd.list.ID, "text", cd.query)
	return c.reload(plan(false, cd.list.ID))
}

func (c *controller) dropFilter(cd *card) tea.Cmd {
	if !cd.clearFilter() {
		return nil
	}
	c.log.Debug("filter cleared", "list_id", cd.list.ID)
	return c.reload(plan(false, cd.list.ID))
}

func (c *controller) statusAnchor(cd *card, it domain.Item) (rect, bool) {
	cell, ok := c.ws.cellFor(cd.list.ID)
	idx := cd.indexOf(it.ID)
	if !ok || idx < 0 || idx < cd.vp.offset || idx >= cd.vp.offset+cd.bodyRows {
		return rect{}, false
	}
	pw := cell.w - 2
	if c.ws.maxed != 0 && cell.w >= inspectorMin {
		pw -= inspectorWide
	}
	sw := c.ws.statuses.width
	return rect{
		x: c.ws.area.x + cell.x + pw - 1 - sw,
		y: c.ws.area.y + cell.y - c.ws.scrollY + 2 + idx - cd.vp.offset,
		w: sw, h: 1,
	}, true
}

func (c *controller) openInspectorStatus(t hitTarget, anchor rect) tea.Cmd {
	cd, ok := c.ws.cards[t.list]
	if !ok {
		return nil
	}
	it, found := cd.find(t.item)
	if !found {
		return nil
	}
	c.ov.popover = newStatusPopover(c.th, cd.list.ID, it, c.ws.statuses.list, anchor)
	return nil
}
