package tui

import (
	"errors"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

// askReads starts a read of each shown list a plan names and returns them
// with their numbers.
func (c *controller) askReads(p reloadPlan) []listRead {
	var ids []int64
	if p.items[allShownLists] {
		ids = slices.Clone(c.ws.shown)
	}
	for id := range p.items {
		if id != allShownLists && c.ws.isShown(id) && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	out := make([]listRead, 0, len(ids))
	for _, id := range ids {
		if cd, ok := c.ws.cards[id]; ok {
			out = append(out, listRead{listID: id, seq: cd.reads.ask()})
		}
	}
	return out
}

func (c *controller) reload(p reloadPlan) tea.Cmd { return c.reloadAfter(p) }

func (c *controller) reloadAfter(p reloadPlan, saves ...*job) tea.Cmd {
	if p.empty() {
		c.ws.marks.settle(saves...)
		return nil
	}
	req := loadRequest{lists: c.askReads(p)}
	if p.summaries {
		req.summaries = c.ws.reads.ask()
	}
	if p.statuses {
		req.statuses = c.ws.statusReads.ask()
	}
	if req.summaries == 0 && req.statuses == 0 && len(req.lists) == 0 {
		c.ws.marks.settle(saves...)
		return nil
	}
	c.log.Debug("reload requested", "summaries", p.summaries, "statuses", p.statuses, "lists", len(req.lists))
	return c.loads.load(req, saves...)
}

func (c *controller) onChange(change domain.Change) reloadPlan {
	return planFor(change, c.ws.isShown)
}

// reloadAll reads all the view shows again, or runs the first load again
// when it failed.
func (c *controller) reloadAll() tea.Cmd {
	if !c.booted {
		return c.loads.boot()
	}
	return c.reload(everything())
}

func (c *controller) scope() domain.ChangeScope {
	if c.ws.follow || !c.booted {
		return domain.ChangeScope{AllLists: true}
	}
	return domain.ChangeScope{ListIDs: slices.Clone(c.ws.shown)}
}

func (c *controller) applyBoot(msg bootMsg) tea.Cmd {
	if msg.err != nil {
		return c.notify("Could not load data: "+msg.err.Error(), true)
	}
	c.booted = true
	view := resolveView(c.view, msg.summaries, c.log)
	c.ws.setStatuses(msg.statuses)
	c.ws.init(msg.summaries, view.ids, view.maxID, view.follow)
	c.viewLists = view.ids
	for _, list := range msg.items {
		if cd, ok := c.ws.cards[list.ListID]; ok {
			cd.set(list.Items)
			c.ws.recount(list.ListID)
		}
	}
	c.ws.revealFocus = true
	if len(view.warnings) > 0 {
		return c.notify(view.warnings[0], true)
	}
	return nil
}

func (c *controller) applyLoaded(msg loadedMsg) tea.Cmd {
	c.ws.marks.settle(msg.settles...)
	if msg.err != nil {
		c.ws.reads.fail(msg.req.summaries)
		c.ws.statusReads.fail(msg.req.statuses)
		for _, r := range msg.req.lists {
			if cd, ok := c.ws.cards[r.listID]; ok {
				cd.reads.fail(r.seq)
			}
		}
		return c.notify("Could not load data: "+msg.err.Error(), true)
	}
	var cmds []tea.Cmd
	if msg.req.statuses != 0 {
		c.ws.receiveStatuses(msg.req.statuses, msg.statuses)
	}
	if msg.req.summaries != 0 {
		cmds = append(cmds, c.applySummaries(msg.req.summaries, msg.summaries))
	}
	for _, r := range msg.req.lists {
		cd, ok := c.ws.cards[r.listID]
		if !ok {
			continue
		}
		c.ws.receiveRows(cd, r.seq, msg.items[r.listID])
		if c.pendingItem != 0 && cd.selectID(c.pendingItem) {
			c.pendingItem = 0
		}
	}
	return tea.Batch(cmds...)
}

func (c *controller) applySummaries(seq int, summaries []domain.ListSummary) tea.Cmd {
	diff, ok := c.ws.receiveSummaries(seq, summaries)
	if !ok {
		return nil
	}
	var cmds []tea.Cmd
	if c.pendingList != 0 {
		cmds = append(cmds, c.revealNewList())
	}
	if len(diff.added) > 0 && c.ws.follow {
		cmds = append(cmds, c.loadNewlyShown(diff.added...))
	}
	if len(diff.removed) > 0 {
		c.log.Info("lists left the view", "list_ids", diff.removed)
	}
	return tea.Batch(cmds...)
}

func (c *controller) revealNewList() tea.Cmd {
	id := c.pendingList
	if _, ok := c.ws.list(id); !ok {
		return nil
	}
	c.pendingList = 0
	if !c.ws.isShown(id) {
		c.ws.show(id)
	}
	c.ws.setFocus(id)
	c.ws.revealFocus = true
	c.log.Info("new list focused", "list_id", id)
	return c.loadNewlyShown(id)
}

func (c *controller) applyResult(msg opResultMsg) tea.Cmd {
	handled := msg.job.finish(msg.err)
	if msg.err != nil {
		if handled || failureOf(msg.err) == writeCancelled {
			return nil
		}
		return c.notify(errorText(msg.err), true)
	}
	if msg.out.selectList != 0 {
		c.pendingList = msg.out.selectList
	}
	if msg.out.selectItem != 0 {
		c.pendingItem = msg.out.selectItem
	}
	cmds := []tea.Cmd{c.reloadAfter(msg.plan, msg.job)}
	switch {
	case len(msg.unchecked) > 0:
		cmds = append(cmds, c.notify(uncheckedNotice(msg.unchecked), false))
	case msg.out.toast != "":
		cmds = append(cmds, c.notify(msg.out.toast, false))
	}
	return tea.Batch(cmds...)
}

const oneLineJoin = " · "

func uncheckedNotice(unchecked []app.FailedCheck) string {
	var checks []string
	for _, f := range unchecked {
		if check := f.Check(); !slices.Contains(checks, check) {
			checks = append(checks, check)
		}
	}
	return "Saved without " + strings.Join(checks, oneLineJoin)
}

func errorText(err error) string {
	var refused *app.RefusedError
	if !errors.As(err, &refused) {
		return err.Error()
	}
	return strings.Join(refused.Lines(), oneLineJoin)
}
