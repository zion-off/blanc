package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/app"
)

func (c *controller) promptAssignee(title string, subject app.Subject, submit func(string) tea.Cmd) tea.Cmd {
	dialog := newAssignModal(c.th.dialog(), title, subject.Assignee(), submit, c.log)
	c.ov.modals.push(dialog)
	return c.suggest.load(subject, dialog.menu, func() bool { return c.ov.modals.has(dialog) })
}
