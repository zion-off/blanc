package tui

import (
	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

const allShownLists int64 = 0

// reloadPlan says what the view reads from the store again.
type reloadPlan struct {
	summaries bool
	statuses  bool
	items     map[int64]bool
}

func (p *reloadPlan) merge(o reloadPlan) {
	p.summaries = p.summaries || o.summaries
	p.statuses = p.statuses || o.statuses
	for id := range o.items {
		if p.items == nil {
			p.items = map[int64]bool{}
		}
		p.items[id] = true
	}
}

func (p reloadPlan) empty() bool { return !p.summaries && !p.statuses && len(p.items) == 0 }

func plan(summaries bool, lists ...int64) reloadPlan {
	p := reloadPlan{summaries: summaries}
	for _, id := range lists {
		if p.items == nil {
			p.items = map[int64]bool{}
		}
		p.items[id] = true
	}
	return p
}

// everything reads all the view shows again.
func everything() reloadPlan {
	return reloadPlan{summaries: true, statuses: true, items: map[int64]bool{allShownLists: true}}
}

// loadRequest numbers each part of a reload, so an answer older than the
// data already shown is dropped. A zero number means the part is not read.
type loadRequest struct {
	summaries int
	statuses  int
	lists     []listRead
}

type listRead struct {
	listID int64
	seq    int
}

type loadedMsg struct {
	req       loadRequest
	summaries []domain.ListSummary
	statuses  []domain.Status
	items     map[int64][]domain.Item
	err       error
}

// bootMsg is the first load, with the subscription made before it (nil
// when the store has no changes to follow).
type bootMsg struct {
	sub       app.Subscription
	summaries []domain.ListSummary
	statuses  []domain.Status
	items     []domain.ListItems
	err       error
}

type opResultMsg struct {
	job       *job
	err       error
	out       outcome
	lists     []int64
	unchecked []app.FailedCheck
}

// moveSavedMsg is the result of saving the place of an item that the view
// moved in the card of listID.
type moveSavedMsg struct {
	opResultMsg
	listID int64
}

type changeMsg struct{ change domain.Change }

type feedClosedMsg struct{}

type reloadTickMsg struct{}

type toastExpiredMsg struct{ seq int }

type filterTickMsg struct {
	list int64
	seq  int
}

type dragScrollMsg struct{}
