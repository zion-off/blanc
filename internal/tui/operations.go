package tui

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strconv"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

type outcome struct {
	selectItem int64
	selectList int64
	toast      string
}

// heldRecords finds the records the view holds, which every write starts
// from.
type heldRecords interface {
	itemSource
	list(id int64) (domain.List, bool)
}

type operations struct {
	ctx        context.Context
	lists      ListService
	items      ItemService
	statuses   StatusService
	held       heldRecords
	checkLimit func() time.Duration
	log        *slog.Logger
	inflight   *inflight
	owner      saveOwner
}

func (o operations) by(owner saveOwner) *operations {
	o.owner = owner
	return &o
}

func (o *operations) run(op string, p reloadPlan, fn func(ctx context.Context) (outcome, error)) tea.Cmd {
	return o.runChecked(op, 1, p, fn)
}

func (o *operations) runChecked(op string, checkedSaves int, p reloadPlan, fn func(ctx context.Context) (outcome, error)) tea.Cmd {
	j := newJob(o.owner)
	wait := o.inflight.save(o.log, op, func() tea.Msg {
		defer close(j.done)
		ctx, cancel := context.WithTimeout(o.ctx, serviceTimeout+time.Duration(checkedSaves)*o.checkLimit())
		defer cancel()
		var unchecked []app.FailedCheck
		ctx = app.WithFailedChecks(ctx, func(f app.FailedCheck) { unchecked = append(unchecked, f) })
		ctx = app.WithCheckStop(app.WithProgress(ctx, j.progress.Report), j.stop)
		started := time.Now()
		out, err := fn(ctx)
		if err != nil {
			o.logFailure(op, err, time.Since(started))
			return opResultMsg{job: j, err: err}
		}
		o.log.Debug("operation done", "op", op, "took", time.Since(started), "unchecked", len(unchecked))
		return opResultMsg{job: j, plan: p, selectItem: out.selectItem, selectList: out.selectList, toast: out.toast, unchecked: unchecked}
	})
	return tea.Batch(wait, j.owner.started(j))
}

func (o *operations) logFailure(op string, err error, took time.Duration) {
	var refused *app.RefusedError
	switch {
	case errors.Is(err, context.Canceled):
		o.log.Debug("operation cancelled", "op", op, "took", took)
	case errors.As(err, &refused):
		o.log.Info("operation refused", "op", op, "error", err, "took", took)
	default:
		o.log.Warn("operation failed", "op", op, "error", err, "took", took)
	}
}

func (o *operations) wait(stderr io.Writer) { o.inflight.wait(o.log, stderr) }

// fail runs a save that fails at once with err.
func (o *operations) fail(op string, err error) tea.Cmd {
	return o.run(op, reloadPlan{}, func(context.Context) (outcome, error) { return outcome{}, err })
}

// withList runs a write on the record of a list the view holds.
func (o *operations) withList(op string, p reloadPlan, id int64, fn func(ctx context.Context, held domain.List) (outcome, error)) tea.Cmd {
	held, found := o.held.list(id)
	if !found {
		return o.fail(op, domain.NotFound("list", strconv.FormatInt(id, 10)))
	}
	return o.run(op, p, func(ctx context.Context) (outcome, error) { return fn(ctx, held) })
}

func (o *operations) createList(name string) tea.Cmd {
	return o.run("create list", reloadPlan{summaries: true}, func(ctx context.Context) (outcome, error) {
		l, err := o.lists.Create(ctx, name, "")
		return outcome{selectList: l.ID, toast: "Created “" + name + "”"}, err
	})
}

func (o *operations) renameList(id int64, name string) tea.Cmd {
	return o.withList("rename list", reloadPlan{summaries: true}, id, func(ctx context.Context, held domain.List) (outcome, error) {
		_, err := o.lists.Update(ctx, held, domain.ListPatch{Name: &name})
		return outcome{}, err
	})
}

func (o *operations) assignList(id int64, assignee string) tea.Cmd {
	return o.withList("assign list", reloadPlan{summaries: true}, id, func(ctx context.Context, held domain.List) (outcome, error) {
		_, err := o.lists.Update(ctx, held, domain.ListPatch{Assignee: &assignee})
		return outcome{}, err
	})
}

func (o *operations) archiveList(id int64, name string) tea.Cmd {
	return o.withList("archive list", reloadPlan{summaries: true}, id, func(ctx context.Context, held domain.List) (outcome, error) {
		_, err := o.lists.SetArchived(ctx, held, true)
		return outcome{toast: "Archived “" + name + "”"}, err
	})
}

func (o *operations) unarchiveList(id int64, name string) tea.Cmd {
	return o.withList("unarchive list", reloadPlan{summaries: true}, id, func(ctx context.Context, held domain.List) (outcome, error) {
		_, err := o.lists.SetArchived(ctx, held, false)
		return outcome{selectList: id, toast: "Restored “" + name + "”"}, err
	})
}

func (o *operations) deleteList(id int64) tea.Cmd {
	return o.withList("delete list", reloadPlan{summaries: true}, id, func(ctx context.Context, held domain.List) (outcome, error) {
		return outcome{toast: "List deleted"}, o.lists.Delete(ctx, held)
	})
}

func (o *operations) addItem(listID int64, draft domain.ItemDraft, at domain.Placement) tea.Cmd {
	return o.run("add item", plan(true, listID), func(ctx context.Context) (outcome, error) {
		it, err := o.items.Add(ctx, listID, draft, at)
		return outcome{selectItem: it.ID}, err
	})
}

func (o *operations) patchItem(op string, listID, id int64, patch domain.ItemPatch) tea.Cmd {
	return o.run(op, plan(true, listID), func(ctx context.Context) (outcome, error) {
		_, err := o.items.Update(ctx, id, patch)
		return outcome{selectItem: id}, err
	})
}

func (o *operations) toggle(listID, id int64) tea.Cmd {
	return o.run("toggle item", plan(true, listID), func(ctx context.Context) (outcome, error) {
		_, err := o.items.Toggle(ctx, id)
		return outcome{selectItem: id}, err
	})
}

func (o *operations) move(listID, id int64, at domain.Placement) tea.Cmd {
	return o.run("move item", plan(true, listID), func(ctx context.Context) (outcome, error) {
		_, err := o.items.Move(ctx, id, at)
		return outcome{selectItem: id}, err
	})
}

func (o *operations) deleteItem(listID, id int64) tea.Cmd {
	return o.run("delete item", plan(true, listID), func(ctx context.Context) (outcome, error) {
		return outcome{toast: "Item deleted"}, o.items.Delete(ctx, id)
	})
}

func (o *operations) moveToList(from, to, itemID int64, at domain.Placement, listName string, selectNext int64) tea.Cmd {
	return o.run("move item to list", plan(true, from, to), func(ctx context.Context) (outcome, error) {
		_, err := o.items.MoveToList(ctx, itemID, to, at)
		return outcome{selectItem: selectNext, toast: "Moved to " + listName}, err
	})
}

func (o *operations) addStatusAndApply(listID, itemID int64, name string, category domain.Category) tea.Cmd {
	p := reloadPlan{statuses: true, summaries: true, items: map[int64]bool{allShownLists: true}}
	return o.runChecked("add status", 2, p, func(ctx context.Context) (outcome, error) {
		key := slugify(name)
		if _, err := o.statuses.Add(ctx, key, name, category); err != nil && !errors.Is(err, domain.ErrAlreadyExists) {
			return outcome{}, err
		}
		_, err := o.items.Update(ctx, itemID, domain.ItemPatch{Status: &key})
		return outcome{selectItem: itemID, toast: "Status “" + name + "” added"}, err
	})
}
