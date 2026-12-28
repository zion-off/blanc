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
		ids = c.ws.wanted()
	}
	for id := range p.items {
		if id != allShownLists && c.ws.wants(id) && !slices.Contains(ids, id) {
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

func (c *controller) reload(p reloadPlan) tea.Cmd {
	if p.empty() {
		return nil
	}
	req := loadRequest{lists: c.askReads(p)}
	if p.summaries {
		req.summaries = c.ws.reads.ask()
	}
	req.statuses = p.statuses
	if req.summaries == 0 && !req.statuses && len(req.lists) == 0 {
		return nil
	}
	c.log.Debug("reload requested", "summaries", p.summaries, "statuses", p.statuses, "lists", len(req.lists))
	return c.loads.load(req)
}

// reloadAll reads all the view shows again, or runs the first load again
// when it failed.
func (c *controller) reloadAll() tea.Cmd {
	if !c.booted {
		return c.loads.boot()
	}
	return c.reload(everything())
}

// scope is what the view watches: every list until it knows its lists,
// then the lists it shows and the lists of its view, hidden or not, so a
// change can show a hidden one again.
func (c *controller) scope() domain.ChangeScope {
	if c.ws.follow || !c.booted {
		return domain.ChangeScope{AllLists: true}
	}
	return domain.ChangeScope{ListIDs: slices.Concat(c.ws.shown, c.ws.viewLists)}
}

func (c *controller) applyBoot(msg bootMsg) tea.Cmd {
	if msg.err != nil {
		return c.notify("Could not load data: "+msg.err.Error(), true)
	}
	c.booted = true
	view := resolveView(c.view, msg.summaries, c.log)
	c.showStatuses(msg.statuses)
	c.ws.init(msg.summaries, view.ids, view.maxID, view.follow)
	c.ws.boardPrefs.hidden = c.columns.restore()
	for _, list := range msg.items {
		if cd, ok := c.ws.cards[list.ListID]; ok {
			cd.set(list.Items)
			c.ws.recount(list.ListID)
		}
	}
	c.hideIdle()
	c.restoreBoard(view.maxID)
	c.ws.revealFocus = true
	if len(view.warnings) > 0 {
		return c.notify(view.warnings[0], true)
	}
	return nil
}

func (c *controller) restoreBoard(maximized int64) {
	if !c.layout.boardOpen() {
		return
	}
	if maximized != 0 {
		c.log.Info("board not reopened; the view starts with a list maximized", "list_id", maximized)
		return
	}
	c.showBoard()
}

func (c *controller) applyLoaded(msg loadedMsg) tea.Cmd {
	if msg.err != nil {
		c.ws.reads.fail(msg.req.summaries)
		for _, r := range msg.req.lists {
			if cd, ok := c.ws.cards[r.listID]; ok {
				cd.reads.fail(r.seq)
			}
		}
		return c.notify("Could not load data: "+msg.err.Error(), true)
	}
	var cmds []tea.Cmd
	if msg.req.statuses {
		c.showStatuses(msg.statuses)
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
	}
	return tea.Batch(cmds...)
}

func (c *controller) applySummaries(seq int, summaries []domain.ListSummary) tea.Cmd {
	diff, ok := c.ws.receiveSummaries(seq, summaries)
	if !ok {
		return nil
	}
	c.hideIdle()
	if len(diff.removed) > 0 {
		c.log.Info("lists left the view", "list_ids", diff.removed)
	}
	return c.loadNewlyShown(diff.added...)
}

func (c *controller) applyResult(msg opResultMsg) tea.Cmd {
	handled := msg.job.finish(msg.err)
	if msg.err != nil {
		c.commands().interrupted()
		return tea.Batch(c.reloadAfterFailure(msg), c.failureNotice(msg, handled))
	}
	return tea.Batch(c.applyOutcome(msg.out), c.resultNotice(msg))
}

// reloadAfterFailure reads the lists of a failed write again, unless
// nothing can have changed: the write was cancelled or a plugin refused it.
func (c *controller) reloadAfterFailure(msg opResultMsg) tea.Cmd {
	if failureOf(msg.err) != writeFailed {
		return nil
	}
	return c.reload(plan(false, msg.lists...))
}

func (c *controller) failureNotice(msg opResultMsg, handled bool) tea.Cmd {
	if handled || failureOf(msg.err) == writeCancelled {
		return nil
	}
	return c.notify(errorText(msg.err), true)
}

func (c *controller) resultNotice(msg opResultMsg) tea.Cmd {
	switch {
	case len(msg.unchecked) > 0:
		return c.notify(uncheckedNotice(msg.unchecked), false)
	case msg.out.toast != "":
		return c.notify(msg.out.toast, false)
	}
	return nil
}

// applyOutcome shows what a write stored, without reading it back.
func (c *controller) applyOutcome(out outcome) tea.Cmd {
	p := c.ws.putStored(out.written, out.deleted)
	if out.status != nil {
		p.merge(c.syncStatuses())
	}
	load := c.applyListOutcome(out)
	if out.selectItem != 0 {
		c.selectHeld(out.selectItem, (*card).reselect)
	}
	if out.addedItem != 0 {
		c.selectHeld(out.addedItem, (*card).selectID)
	}
	return tea.Batch(c.loadNewlyShown(load...), c.sched.request(p))
}

// applyListOutcome stores the lists a write stored and returns the lists
// that became shown and must be read.
func (c *controller) applyListOutcome(out outcome) (load []int64) {
	if out.newList != nil {
		c.ws.putList(*out.newList)
		c.focusList(out.newList.ID)
		c.ws.startEmpty(out.newList.ID)
	}
	if out.list != nil {
		load = c.ws.putList(*out.list).added
	}
	if out.removedList != 0 {
		c.dropList(out.removedList)
	}
	if out.selectList != 0 && c.focusList(out.selectList) {
		load = append(load, out.selectList)
	}
	return load
}

// focusList shows and focuses a list the view just created or restored. It
// reports whether the list was hidden until now.
func (c *controller) focusList(id int64) (shownNow bool) {
	if _, ok := c.ws.list(id); !ok {
		return false
	}
	shownNow = c.ws.show(id)
	c.ws.setFocus(cardOf(id))
	c.ws.revealFocus = true
	c.log.Info("list focused", "list_id", id)
	return shownNow
}

func (c *controller) selectHeld(id int64, choose func(*card, int64) bool) {
	for _, cd := range c.ws.cards {
		if choose(cd, id) {
			return
		}
	}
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
