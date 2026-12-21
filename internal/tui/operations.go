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

// outcome is what a write changed, as stored, so the view can show it
// without reading it back.
type outcome struct {
	written     domain.ItemsWritten
	deleted     []domain.Item
	list        *domain.List
	newList     *domain.List
	removedList int64
	status      *domain.Status
	selectItem  int64
	selectList  int64
	toast       string
}

// write describes one save: plan names what the view reads again once it
// has saved.
type write struct {
	op     string
	checks int
	plan   reloadPlan
}

func saveOf(op string, p reloadPlan) write {
	return write{op: op, checks: 1, plan: p}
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

func (o *operations) run(w write, fn func(ctx context.Context) (outcome, error)) tea.Cmd {
	j := newJob(o.owner)
	wait := o.inflight.save(o.log, w.op, func() tea.Msg {
		defer close(j.done)
		ctx, cancel := context.WithTimeout(o.ctx, serviceTimeout+time.Duration(w.checks)*o.checkLimit())
		defer cancel()
		var unchecked []app.FailedCheck
		ctx = app.WithFailedChecks(ctx, func(f app.FailedCheck) { unchecked = append(unchecked, f) })
		ctx = app.WithCheckStop(app.WithProgress(ctx, j.progress.Report), j.stop)
		started := time.Now()
		out, err := fn(ctx)
		if err != nil {
			o.logFailure(w.op, err, time.Since(started))
			return opResultMsg{job: j, err: err}
		}
		o.log.Debug("operation done", "op", w.op, "took", time.Since(started), "unchecked", len(unchecked))
		return opResultMsg{job: j, plan: w.plan, out: out, unchecked: unchecked}
	})
	return tea.Batch(wait, j.owner.started(j))
}

// failureKind says why a write failed.
type failureKind int

const (
	writeFailed failureKind = iota
	writeCancelled
	writeRefused
)

func failureOf(err error) failureKind {
	var refusal *app.RefusedError
	switch {
	case errors.Is(err, context.Canceled):
		return writeCancelled
	case errors.As(err, &refusal):
		return writeRefused
	}
	return writeFailed
}

func (o *operations) logFailure(op string, err error, took time.Duration) {
	switch failureOf(err) {
	case writeCancelled:
		o.log.Debug("operation cancelled", "op", op, "took", took)
	case writeRefused:
		o.log.Info("operation refused", "op", op, "error", err, "took", took)
	default:
		o.log.Warn("operation failed", "op", op, "error", err, "took", took)
	}
}

func (o *operations) wait(stderr io.Writer) { o.inflight.wait(o.log, stderr) }

// fail runs a save that fails at once with err.
func (o *operations) fail(w write, err error) tea.Cmd {
	return o.run(w, func(context.Context) (outcome, error) { return outcome{}, err })
}

// withItem runs a write on the record of an item the view holds. An item
// the view no longer holds fails the save as not found.
func (o *operations) withItem(w write, listID, id int64, fn func(ctx context.Context, held domain.Item) (outcome, error)) tea.Cmd {
	held, found := o.held.item(listID, id)
	if !found {
		return o.fail(w, domain.NotFound("item", strconv.FormatInt(id, 10)))
	}
	return o.run(w, func(ctx context.Context) (outcome, error) { return fn(ctx, held) })
}

// withList runs a write on the record of a list the view holds.
func (o *operations) withList(w write, id int64, fn func(ctx context.Context, held domain.List) (outcome, error)) tea.Cmd {
	held, found := o.held.list(id)
	if !found {
		return o.fail(w, domain.NotFound("list", strconv.FormatInt(id, 10)))
	}
	return o.run(w, func(ctx context.Context) (outcome, error) { return fn(ctx, held) })
}

func stored(l domain.List, err error) (outcome, error) { return outcome{list: &l}, err }

func (o *operations) createList(name string) tea.Cmd {
	return o.run(saveOf("create list", reloadPlan{summaries: true}), func(ctx context.Context) (outcome, error) {
		l, err := o.lists.Create(ctx, name, "")
		return outcome{newList: &l, toast: "Created “" + name + "”"}, err
	})
}

func (o *operations) renameList(id int64, name string) tea.Cmd {
	return o.withList(saveOf("rename list", reloadPlan{summaries: true}), id, func(ctx context.Context, held domain.List) (outcome, error) {
		return stored(o.lists.Update(ctx, held, domain.ListPatch{Name: &name}))
	})
}

func (o *operations) assignList(id int64, assignee string) tea.Cmd {
	return o.withList(saveOf("assign list", reloadPlan{summaries: true}), id, func(ctx context.Context, held domain.List) (outcome, error) {
		return stored(o.lists.Update(ctx, held, domain.ListPatch{Assignee: &assignee}))
	})
}

func (o *operations) archiveList(id int64, name string) tea.Cmd {
	return o.withList(saveOf("archive list", reloadPlan{summaries: true}), id, func(ctx context.Context, held domain.List) (outcome, error) {
		out, err := stored(o.lists.SetArchived(ctx, held, true))
		out.toast = "Archived “" + name + "”"
		return out, err
	})
}

func (o *operations) unarchiveList(id int64, name string) tea.Cmd {
	return o.withList(saveOf("unarchive list", reloadPlan{summaries: true}), id, func(ctx context.Context, held domain.List) (outcome, error) {
		out, err := stored(o.lists.SetArchived(ctx, held, false))
		out.selectList, out.toast = id, "Restored “"+name+"”"
		return out, err
	})
}

func (o *operations) deleteList(id int64) tea.Cmd {
	return o.withList(saveOf("delete list", reloadPlan{summaries: true}), id, func(ctx context.Context, held domain.List) (outcome, error) {
		return outcome{removedList: id, toast: "List deleted"}, o.lists.Delete(ctx, held)
	})
}

func (o *operations) addItem(listID int64, draft domain.ItemDraft, at domain.Placement) tea.Cmd {
	return o.run(saveOf("add item", plan(true, listID)), func(ctx context.Context) (outcome, error) {
		written, err := o.items.Add(ctx, listID, at, []domain.ItemDraft{draft})
		if err != nil {
			return outcome{}, err
		}
		return outcome{written: written, selectItem: written.Items[0].ID}, nil
	})
}

func (o *operations) patchItem(op string, listID, id int64, patch domain.ItemPatch) tea.Cmd {
	return o.withItem(saveOf(op, plan(true, listID)), listID, id, func(ctx context.Context, held domain.Item) (outcome, error) {
		written, err := o.items.Update(ctx, []domain.Item{held}, patch)
		return outcome{written: written, selectItem: id}, err
	})
}

func (o *operations) toggle(listID, id int64) tea.Cmd {
	return o.withItem(saveOf("toggle item", plan(true, listID)), listID, id, func(ctx context.Context, held domain.Item) (outcome, error) {
		written, err := o.items.Toggle(ctx, held)
		return outcome{written: written, selectItem: id}, err
	})
}

func (o *operations) move(listID, id int64, at domain.Placement) tea.Cmd {
	return o.withItem(saveOf("move item", plan(true, listID)), listID, id, func(ctx context.Context, held domain.Item) (outcome, error) {
		written, err := o.items.Move(ctx, held, at)
		return outcome{written: written, selectItem: id}, err
	})
}

func (o *operations) deleteItem(listID, id int64) tea.Cmd {
	return o.withItem(saveOf("delete item", plan(true, listID)), listID, id, func(ctx context.Context, held domain.Item) (outcome, error) {
		return outcome{deleted: []domain.Item{held}, toast: "Item deleted"}, o.items.Delete(ctx, []domain.Item{held})
	})
}

func (o *operations) moveToList(from, to, itemID int64, at domain.Placement, listName string, selectNext int64) tea.Cmd {
	return o.withItem(saveOf("move item to list", plan(true, from, to)), from, itemID, func(ctx context.Context, held domain.Item) (outcome, error) {
		written, err := o.items.MoveToList(ctx, held, to, at)
		return outcome{written: written, selectItem: selectNext, toast: "Moved to " + listName}, err
	})
}

func (o *operations) addStatusAndApply(listID, itemID int64, name string, category domain.Category) tea.Cmd {
	w := saveOf("add status", reloadPlan{statuses: true, summaries: true, items: map[int64]bool{allShownLists: true}})
	w.checks = 2
	return o.withItem(w, listID, itemID, func(ctx context.Context, held domain.Item) (outcome, error) {
		out := outcome{selectItem: itemID, toast: "Status “" + name + "” added"}
		key := slugify(name)
		status, err := o.statuses.Add(ctx, key, name, category)
		switch {
		case err == nil:
			out.status = &status
		case !errors.Is(err, domain.ErrAlreadyExists):
			return outcome{}, err
		}
		out.written, err = o.items.Update(ctx, []domain.Item{held}, domain.ItemPatch{Status: &key})
		return out, err
	})
}
