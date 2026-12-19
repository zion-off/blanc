package plugins

import (
	"strings"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/payload"
)

type subjectPayload struct {
	Kind       string        `json:"kind"`
	Item       *payload.Item `json:"item,omitempty"`
	List       *payload.List `json:"list,omitempty"`
	AssigneeID string        `json:"assignee_id"`
}

func (p *plugin) owns(assignee string) (string, bool) {
	owner, id, ok := strings.Cut(assignee, ":")
	if !ok || owner != p.spec.Name {
		return "", false
	}
	return id, true
}

func (p *plugin) subject(s app.Subject) subjectPayload {
	id, _ := p.owns(s.Assignee())
	switch {
	case s.Item != nil:
		return subjectPayload{Kind: "item", Item: payload.FromItem(s.Item), AssigneeID: id}
	case s.List != nil:
		return subjectPayload{Kind: "list", List: payload.FromList(s.List), AssigneeID: id}
	}
	return subjectPayload{}
}
