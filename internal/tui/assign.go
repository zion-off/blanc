package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/app"
)

func (c *controller) promptAssignee(title string, subject app.Subject, submit func(save *saveState, assignee string) tea.Cmd) tea.Cmd {
	dialog := newAssignModal(c.th.dialog(), title, subject.Assignee(), submit, c.log)
	read, stop := c.suggest.load(subject, dialog.menu)
	dialog.closeHook = closeHook(stop)
	c.ov.modals.push(dialog)
	return read
}
