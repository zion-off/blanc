package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/domain"
)

var clickedFields = map[hitKind]fieldKind{
	hitInspectorTitle:    fieldTitle,
	hitInspectorAssignee: fieldAssignee,
	hitInspectorNotes:    fieldNotes,
}

func (c *controller) editField(a action, kind fieldKind, dialog func(cd *card, it domain.Item) tea.Cmd) tea.Cmd {
	return c.withItem(a, func(cd *card, it domain.Item) tea.Cmd {
		if !c.ws.inspectorShown(cd.list.ID) {
			return dialog(cd, it)
		}
		cd.selectID(it.ID)
		return c.ov.editor.begin(editRequest{target: editTarget{cd.list.ID, it.ID}, kind: kind})
	})
}

func (c *controller) editFromClick(t hitTarget) tea.Cmd {
	return c.ov.editor.begin(editRequest{target: editTarget{t.list, t.item}, kind: clickedFields[t.kind]})
}

func (p *pointer) editorPress(x, y int) tea.Cmd {
	if !p.ov.editor.admits(modalMouse{x: x, y: y, kind: mousePress}) {
		return nil
	}
	switch t := p.hits.at(x, y); t.kind {
	case hitInspectorEditor:
		return nil
	case hitInspectorSuggestion:
		return p.ov.editor.pick(t.index)
	}
	p.clicks.reset()
	return p.ov.editor.clickAway()
}

func (c *controller) promptEditMeta(a action) tea.Cmd {
	return c.withItem(a, func(cd *card, it domain.Item) tea.Cmd {
		if !c.ws.inspectorShown(cd.list.ID) {
			return c.notify("Metadata is edited in the maximized view.", false)
		}
		cd.selectID(it.ID)
		return c.addMeta(editTarget{cd.list.ID, it.ID})
	})
}

func (c *controller) addMeta(t editTarget) tea.Cmd {
	return c.ov.editor.begin(editRequest{target: t, kind: fieldMetaKey})
}

func (c *controller) clickMeta(t hitTarget) tea.Cmd {
	target := editTarget{t.list, t.item}
	if t.kind == hitInspectorMetaAdd {
		return c.addMeta(target)
	}
	cd, ok := c.ws.cards[t.list]
	if !ok {
		c.log.Debug("metadata click ignored; list is gone", "list_id", t.list)
		return nil
	}
	it, found := cd.find(t.item)
	keys := it.Meta.Keys()
	if !found || t.index >= len(keys) {
		c.log.Debug("metadata click ignored; entry is gone", "list_id", t.list, "item_id", t.item, "index", t.index)
		return nil
	}
	if t.kind == hitInspectorMetaRemove {
		c.log.Info("removing metadata key", "item_id", it.ID, "key", keys[t.index])
		return c.marking(metaMark(t.item, keys[t.index])).unsetMeta(t.list, t.item, keys[t.index])
	}
	return c.ov.editor.begin(editRequest{target: target, kind: fieldMetaValue, key: keys[t.index]})
}
