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

func (c *controller) editField(a action, kind fieldKind, dialog func(cd *card, it domain.Item)) tea.Cmd {
	return c.withItem(a, func(cd *card, it domain.Item) tea.Cmd {
		if !c.ws.inspectorShown(cd.list.ID) {
			dialog(cd, it)
			return nil
		}
		cd.selectID(it.ID)
		return c.ov.editor.begin(editRequest{target: editTarget{cd.list.ID, it.ID}, kind: kind})
	})
}

func (c *controller) editFromClick(t hitTarget) tea.Cmd {
	return c.ov.editor.begin(editRequest{target: editTarget{t.list, t.item}, kind: clickedFields[t.kind]})
}

func (p *pointer) editorPress(x, y int) tea.Cmd {
	if p.hits.at(x, y).kind == hitInspectorEditor {
		return nil
	}
	p.clicks.reset()
	return p.ov.editor.clickAway()
}
