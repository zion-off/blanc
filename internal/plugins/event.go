package plugins

import (
	"maps"
	"time"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/payload"
)

type eventPayload struct {
	payload.Event
	Before           *recordPayload `json:"before,omitempty"`
	Changed          []string       `json:"changed,omitzero"`
	AssigneeID       string         `json:"assignee_id"`
	BeforeAssigneeID string         `json:"before_assignee_id"`
	ProtocolVersion  int            `json:"protocol_version"`
}

type recordPayload struct {
	Item *payload.Item `json:"item,omitempty"`
	List *payload.List `json:"list,omitempty"`
}

type delivery struct {
	name     string
	author   string
	assignee string
	before   string
	payload  eventPayload
	queued   time.Time
}

func newDelivery(e domain.Event) delivery {
	d := delivery{
		name:    e.Name,
		author:  e.Author.String(),
		payload: eventPayload{Event: payload.FromEvent(e), ProtocolVersion: ProtocolVersion},
		queued:  time.Now(),
	}
	switch {
	case e.Item != nil:
		d.assignee = e.Item.Assignee
		if prev := e.PreviousItem; prev != nil {
			d.before = prev.Assignee
			d.payload.Before = &recordPayload{Item: payload.FromItem(prev)}
			d.payload.Changed = itemChanges(*prev, *e.Item)
		}
	case e.List != nil:
		d.assignee = e.List.Assignee
		if prev := e.PreviousList; prev != nil {
			d.before = prev.Assignee
			d.payload.Before = &recordPayload{List: payload.FromList(prev)}
			d.payload.Changed = listChanges(*prev, *e.List)
		}
	}
	return d
}

func (p *plugin) authored(d delivery) bool { return d.author == "plugin:"+p.spec.Name }

func (d delivery) recordAttrs() []any {
	switch e := d.payload.Event; {
	case e.Item != nil:
		return []any{"item_id", e.Item.ID, "list_id", e.Item.ListID}
	case e.List != nil:
		return []any{"list_id", e.List.ID}
	case e.Status != nil:
		return []any{"status", e.Status.Key}
	}
	return nil
}

func (p *plugin) wants(d delivery, subscribed bool) bool {
	if p.authored(d) {
		return false
	}
	_, ownsNew := p.owns(d.assignee)
	if ownsNew && d.author == d.assignee {
		return false
	}
	_, ownsOld := p.owns(d.before)
	return ownsNew || ownsOld || subscribed
}

func (p *plugin) payload(d delivery) eventPayload {
	input := d.payload
	input.AssigneeID, _ = p.owns(d.assignee)
	input.BeforeAssigneeID, _ = p.owns(d.before)
	return input
}

type changes []string

func (c changes) add(field string, differs bool) changes {
	if differs {
		return append(c, field)
	}
	return c
}

func itemChanges(before, after domain.Item) []string {
	return changes{}.
		add("title", before.Title != after.Title).
		add("notes", before.Notes != after.Notes).
		add("status", before.Status != after.Status).
		add("assignee", before.Assignee != after.Assignee).
		add("list_id", before.ListID != after.ListID).
		add("rank", before.Rank != after.Rank).
		add("created_by", before.CreatedBy != after.CreatedBy).
		add("meta", !maps.Equal(before.Meta, after.Meta))
}

func listChanges(before, after domain.List) []string {
	return changes{}.
		add("assignee", before.Assignee != after.Assignee).
		add("name", before.Name != after.Name).
		add("archived", before.Archived != after.Archived).
		add("meta", !maps.Equal(before.Meta, after.Meta))
}
