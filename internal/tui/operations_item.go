package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/domain"
)

const (
	opEditTitle  = "edit title"
	opAssignItem = "assign item"
	opEditNotes  = "edit notes"
)

func (o *operations) setTitle(listID, itemID int64, title string) tea.Cmd {
	return o.patchItem(opEditTitle, listID, itemID, domain.ItemPatch{Title: &title})
}

func (o *operations) setAssignee(listID, itemID int64, assignee string) tea.Cmd {
	return o.patchItem(opAssignItem, listID, itemID, domain.ItemPatch{Assignee: &assignee})
}

func (o *operations) setNotes(listID, itemID int64, notes string) tea.Cmd {
	return o.patchItem(opEditNotes, listID, itemID, domain.ItemPatch{Notes: &notes})
}
