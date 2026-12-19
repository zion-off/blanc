package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/domain"
)

const (
	opEditTitle  = "edit title"
	opAssignItem = "assign item"
	opEditNotes  = "edit notes"
	opSetMeta    = "set metadata"
	opUnsetMeta  = "remove metadata"
)

type itemSaves interface {
	setTitle(listID, itemID int64, title string) tea.Cmd
	setAssignee(listID, itemID int64, assignee string) tea.Cmd
	setNotes(listID, itemID int64, notes string) tea.Cmd
	setMeta(listID, itemID int64, key, value string) tea.Cmd
	unsetMeta(listID, itemID int64, key string) tea.Cmd
}

var _ itemSaves = (*operations)(nil)

func (o *operations) setTitle(listID, itemID int64, title string) tea.Cmd {
	return o.patchItem(opEditTitle, listID, itemID, domain.ItemPatch{Title: &title})
}

func (o *operations) setAssignee(listID, itemID int64, assignee string) tea.Cmd {
	return o.patchItem(opAssignItem, listID, itemID, domain.ItemPatch{Assignee: &assignee})
}

func (o *operations) setNotes(listID, itemID int64, notes string) tea.Cmd {
	return o.patchItem(opEditNotes, listID, itemID, domain.ItemPatch{Notes: &notes})
}

func (o *operations) setMeta(listID, itemID int64, key, value string) tea.Cmd {
	o.log.Debug("setting item metadata", "item_id", itemID, "key", key)
	patch := domain.ItemPatch{Meta: domain.MetaPatch{Set: domain.Meta{key: value}}}
	return o.patchItem(opSetMeta, listID, itemID, patch)
}

func (o *operations) unsetMeta(listID, itemID int64, key string) tea.Cmd {
	o.log.Debug("removing item metadata", "item_id", itemID, "key", key)
	patch := domain.ItemPatch{Meta: domain.MetaPatch{Unset: []string{key}}}
	return o.patchItem(opUnsetMeta, listID, itemID, patch)
}
