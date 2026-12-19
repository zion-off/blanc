package tui

import (
	"context"
	"errors"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

func (c *controller) queries(p reloadPlan) []itemQuery {
	var ids []int64
	if p.items[allShownLists] {
		ids = slices.Clone(c.ws.shown)
	}
	for id := range p.items {
		if id != allShownLists && c.ws.isShown(id) && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	out := make([]itemQuery, 0, len(ids))
	for _, id := range ids {
		if cd, ok := c.ws.cards[id]; ok {
			out = append(out, itemQuery{listID: id, text: cd.query})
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
	c.log.Debug("reload requested", "summaries", p.summaries, "statuses", p.statuses, "lists", len(p.items))
	return c.loads.load(p, c.queries(p), saves...)
}

func (c *controller) onChange(change domain.Change) reloadPlan {
	return planFor(change, c.ws.isShown)
}

func (c *controller) scope() domain.ChangeScope {
	if c.ws.follow {
		return domain.ChangeScope{AllLists: true}
	}
	return domain.ChangeScope{ListIDs: slices.Clone(c.ws.shown)}
}

func (c *controller) applyBoot(msg bootMsg) tea.Cmd {
	if msg.err != nil {
		return c.notify("Could not load data: "+msg.err.Error(), true)
	}
	c.ws.statuses = newStatusBook(msg.statuses)
	c.ws.init(msg.summaries, msg.ids, msg.maxID, msg.follow)
	c.viewLists = msg.ids
	cmds := []tea.Cmd{c.reload(reloadPlan{items: map[int64]bool{allShownLists: true}})}
	if len(msg.warnings) > 0 {
		cmds = append(cmds, c.notify(msg.warnings[0], true))
	}
	c.ws.revealFocus = true
	return tea.Batch(cmds...)
}

func (c *controller) applyLoaded(msg loadedMsg) tea.Cmd {
	c.ws.marks.settle(msg.settles...)
	if msg.err != nil {
		return c.notify("Could not load data: "+msg.err.Error(), true)
	}
	var cmds []tea.Cmd
	if msg.plan.statuses {
		c.ws.statuses = newStatusBook(msg.statuses)
	}
	if msg.plan.summaries {
		diff := c.ws.setSummaries(msg.summaries)
		if c.pendingList != 0 {
			cmds = append(cmds, c.revealNewList())
		}
		if len(diff.added) > 0 && c.ws.follow {
			cmds = append(cmds, c.loadNewlyShown(diff.added...))
		}
		if len(diff.removed) > 0 {
			c.log.Info("lists left the view", "list_ids", diff.removed)
		}
	}
	for id, res := range msg.items {
		cd, ok := c.ws.cards[id]
		if !ok || cd.query != res.text {
			continue
		}
		cd.setItems(res.items)
		if c.pendingItem != 0 && cd.selectID(c.pendingItem) {
			c.pendingItem = 0
		}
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
		if handled || errors.Is(msg.err, context.Canceled) {
			return nil
		}
		return c.notify(errorText(msg.err), true)
	}
	if msg.selectList != 0 {
		c.pendingList = msg.selectList
	}
	if msg.selectItem != 0 {
		c.pendingItem = msg.selectItem
	}
	cmds := []tea.Cmd{c.reloadAfter(msg.plan, msg.job)}
	switch {
	case len(msg.unchecked) > 0:
		cmds = append(cmds, c.notify(uncheckedNotice(msg.unchecked), false))
	case msg.toast != "":
		cmds = append(cmds, c.notify(msg.toast, false))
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
