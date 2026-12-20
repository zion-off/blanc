package tui

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

type actionsRequest struct {
	subject app.Subject
	noun    string
	name    string
}

type actionsMsg struct {
	actionsRequest
	actions []app.Action
	err     error
}

type pendingActions struct {
	reportFeed
	answer actionsMsg
	cancel context.CancelFunc
}

func (p *pendingActions) wait(picker *pickerModal) tea.Cmd {
	return p.until(
		func(r app.Report) tea.Msg { return pickerProgressMsg{pending: p, picker: picker, text: r.Text} },
		func() tea.Msg {
			p.cancel()
			return lateActionsMsg{actionsMsg: p.answer, picker: picker}
		},
	)
}

func (p *pendingActions) stop() { p.cancel() }

type actionsLoadingMsg struct {
	actionsRequest
	pending *pendingActions
}

type lateActionsMsg struct {
	actionsMsg
	picker *pickerModal
}

type pickerProgressMsg struct {
	pending *pendingActions
	picker  *pickerModal
	text    string
}

type actionDoneMsg struct {
	run     *runningAction
	message string
	err     error
}

type runningAction struct {
	reportFeed
	action app.Action
	notice *runningNotice
}

func newRunningAction(action app.Action, notice *runningNotice) *runningAction {
	return &runningAction{reportFeed: newReportFeed(), action: action, notice: notice}
}

func (a *runningAction) nextReport() tea.Cmd {
	return a.next(func(r app.Report) tea.Msg { return runningActionProgressMsg{run: a, text: r.Text} })
}

type runningActionProgressMsg struct {
	run  *runningAction
	text string
}

type actionRunner struct {
	runs     context.Context
	menus    context.Context
	actions  app.ActionProvider
	log      *slog.Logger
	inflight *inflight
}

func (r *actionRunner) list(subject app.Subject, noun, name string) tea.Cmd {
	req := actionsRequest{subject: subject, noun: noun, name: name}
	return func() tea.Msg {
		ctx, cancel := context.WithCancel(r.menus)
		pending := &pendingActions{reportFeed: newReportFeed(), cancel: cancel}
		go func() {
			pending.answer = r.fetch(app.WithProgress(ctx, pending.progress.Report), req)
			close(pending.done)
		}()
		grace := time.NewTimer(app.LoadingGrace)
		defer grace.Stop()
		select {
		case <-pending.done:
			cancel()
			return pending.answer
		case <-grace.C:
			r.log.Debug("actions still loading; opening the picker", "subject", noun)
			return actionsLoadingMsg{actionsRequest: req, pending: pending}
		}
	}
}

func (r *actionRunner) fetch(ctx context.Context, req actionsRequest) actionsMsg {
	started := time.Now()
	actions, err := r.actions.Actions(ctx, req.subject)
	attrs := []any{"subject", req.noun, "took", time.Since(started)}
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		r.log.Debug("actions not listed; the request was cancelled", attrs...)
	case err != nil:
		r.log.Warn("actions unavailable", append(attrs, "error", err)...)
	default:
		r.log.Debug("actions listed", append(attrs, "count", len(actions))...)
	}
	return actionsMsg{actionsRequest: req, actions: actions, err: err}
}

func (r *actionRunner) run(subject app.Subject, run *runningAction, input string) tea.Cmd {
	action := run.action
	return r.inflight.action(r.log, "run action", func() tea.Msg {
		defer close(run.done)
		started := time.Now()
		message, err := r.actions.Run(app.WithProgress(r.runs, run.progress.Report), subject, action.Request(input))
		attrs := []any{"source", action.Source, "action", action.ID, "took", time.Since(started)}
		if err != nil {
			r.log.Warn("action failed", append(attrs, "error", err)...)
		} else {
			r.log.Info("action ran", attrs...)
		}
		return actionDoneMsg{run: run, message: message, err: err}
	})
}

func (c *controller) openItemActions(a action) tea.Cmd {
	return c.withItem(a, func(_ *card, it domain.Item) tea.Cmd {
		return c.actions.list(app.ItemSubject(it), "item", it.Title)
	})
}

func (c *controller) openListActions(a action) tea.Cmd {
	cd, ok := c.card(a)
	if !ok {
		return c.notify("No list focused.", true)
	}
	return c.actions.list(app.ListSubject(cd.list.List), "list", cd.list.Name)
}

func (c *controller) openLoadingActions(msg actionsLoadingMsg) tea.Cmd {
	if c.refuseOverDialog(msg.noun) {
		msg.pending.stop()
		return nil
	}
	picker := newLoadingPickerModal(c.th.dialog(), actionsTitle(msg.name), msg.pending.stop)
	c.ov.modals.push(picker)
	return msg.pending.wait(picker)
}

func (c *controller) applyActions(msg actionsMsg) tea.Cmd {
	if notice, ok := c.actionsNotice(msg); ok {
		return notice
	}
	if c.refuseOverDialog(msg.noun) {
		return nil
	}
	c.ov.modals.push(newPickerModal(c.th.dialog(), actionsTitle(msg.name), actionOptions(msg.actions), 0, c.actionPicked(msg)))
	return nil
}

func (c *controller) fillLoadingActions(msg lateActionsMsg) tea.Cmd {
	if !c.ov.modals.has(msg.picker) {
		c.log.Debug("actions dropped; the picker is closed", "subject", msg.noun, "count", len(msg.actions))
		return nil
	}
	if notice, ok := c.actionsNotice(msg.actionsMsg); ok {
		c.ov.modals.remove(msg.picker)
		return notice
	}
	msg.picker.fill(actionOptions(msg.actions), 0, c.actionPicked(msg.actionsMsg))
	return nil
}

func (c *controller) showPickerProgress(msg pickerProgressMsg) tea.Cmd {
	if !c.ov.modals.has(msg.picker) {
		c.log.Debug("actions progress dropped; the picker is closed")
		return nil
	}
	msg.picker.showLoadingReport(msg.text)
	return msg.pending.wait(msg.picker)
}

func (c *controller) actionsNotice(msg actionsMsg) (tea.Cmd, bool) {
	switch {
	case msg.err != nil:
		return c.notify(firstLine(msg.err.Error()), true), true
	case len(msg.actions) == 0:
		return c.notify("No actions for this "+msg.noun+".", false), true
	}
	return nil, false
}

func (c *controller) refuseOverDialog(noun string) bool {
	if !c.inputOpen() {
		return false
	}
	c.log.Debug("actions menu not opened; the user is in another dialog", "subject", noun)
	return true
}

func actionOptions(actions []app.Action) []pickerOption {
	options := make([]pickerOption, len(actions))
	for i, act := range actions {
		options[i] = pickerOption{label: act.Source + ": " + act.Label}
	}
	return options
}

func (c *controller) actionPicked(msg actionsMsg) func(*noticeSave, int) tea.Cmd {
	return func(_ *noticeSave, idx int) tea.Cmd { return c.startAction(msg.subject, msg.actions[idx]) }
}

func actionsTitle(name string) string { return "Actions for “" + truncate(name, 20) + "”" }

func (c *controller) inputOpen() bool {
	cd := c.ws.focused()
	return c.ov.modals.open() || c.ov.popover != nil || c.ov.editor.active() || c.ov.field.active || cd != nil && cd.filtering
}

func (c *controller) startAction(subject app.Subject, act app.Action) tea.Cmd {
	if act.Input == nil {
		return c.runAction(subject, act, "")
	}
	c.ov.modals.push(newInputModal(c.th.dialog(), inputSpec{title: act.Source + ": " + act.Label, hint: act.Input.Prompt, initial: act.Input.Default, allowEmpty: true}, func(_ *saveState, input string) tea.Cmd {
		return c.runAction(subject, act, input)
	}))
	return nil
}

func (c *controller) runAction(subject app.Subject, act app.Action, input string) tea.Cmd {
	run := newRunningAction(act, c.toast.startRunning(act.Label))
	return tea.Batch(c.actions.run(subject, run, input), run.nextReport())
}

func (c *controller) showRunningActionProgress(msg runningActionProgressMsg) tea.Cmd {
	c.toast.report(msg.run.notice, msg.text)
	return msg.run.nextReport()
}

func (c *controller) applyActionDone(msg actionDoneMsg) tea.Cmd {
	c.toast.stopRunning(msg.run.notice)
	if msg.err != nil {
		return c.notify(firstLine(msg.err.Error()), true)
	}
	if text := firstLine(msg.message); text != "" {
		return c.notify(text, false)
	}
	return c.notify("Ran “"+msg.run.action.Label+"”.", false)
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(line)
}
