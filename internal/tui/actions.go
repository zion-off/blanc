package tui

import (
	"context"
	"log/slog"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

type actionsMsg struct {
	subject app.Subject
	noun    string
	name    string
	actions []app.Action
	err     error
}

type actionDoneMsg struct {
	label   string
	message string
	err     error
}

type actionRunner struct {
	ctx      context.Context
	actions  app.ActionProvider
	log      *slog.Logger
	inflight *inflight
}

func (r *actionRunner) list(subject app.Subject, noun, name string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(r.ctx, serviceTimeout)
		defer cancel()
		actions, err := r.actions.Actions(ctx, subject)
		if err != nil {
			r.log.Warn("actions unavailable", "subject", noun, "error", err)
		} else {
			r.log.Debug("actions listed", "subject", noun, "count", len(actions))
		}
		return actionsMsg{subject: subject, noun: noun, name: name, actions: actions, err: err}
	}
}

func (r *actionRunner) run(subject app.Subject, action app.Action, input string) tea.Cmd {
	return r.inflight.start(r.log, "run action", func() tea.Msg {
		started := time.Now()
		message, err := r.actions.Run(r.ctx, subject, action, input)
		attrs := []any{"source", action.Source, "action", action.ID, "took", time.Since(started)}
		if err != nil {
			r.log.Warn("action failed", append(attrs, "error", err)...)
		} else {
			r.log.Info("action ran", attrs...)
		}
		return actionDoneMsg{label: action.Label, message: message, err: err}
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

func (c *controller) applyActions(msg actionsMsg) tea.Cmd {
	switch {
	case msg.err != nil:
		return c.notify(firstLine(msg.err.Error()), true)
	case len(msg.actions) == 0:
		return c.notify("No actions for this "+msg.noun+".", false)
	case c.inputOpen():
		c.log.Debug("actions menu not opened; the user is in another dialog", "subject", msg.noun)
		return nil
	}
	options := make([]pickerOption, len(msg.actions))
	for i, act := range msg.actions {
		options[i] = pickerOption{label: act.Source + ": " + act.Label, glyph: "▸", color: c.th.accentText}
	}
	c.ov.modals.push(newPickerModal(c.th.dialog(), "Actions for “"+truncate(msg.name, 20)+"”", options, 0, func(idx int) tea.Cmd {
		return c.startAction(msg.subject, msg.actions[idx])
	}))
	return nil
}

func (c *controller) inputOpen() bool {
	cd := c.ws.focused()
	return c.ov.modals.open() || c.ov.popover != nil || c.ov.editor.active() || c.ov.field.active || cd != nil && cd.filtering
}

func (c *controller) startAction(subject app.Subject, act app.Action) tea.Cmd {
	if act.Input == nil {
		return c.runAction(subject, act, "")
	}
	c.ov.modals.push(newInputModal(c.th.dialog(), act.Source+": "+act.Label, act.Input.Prompt, act.Input.Default, true, func(input string) tea.Cmd {
		return c.runAction(subject, act, input)
	}))
	return nil
}

func (c *controller) runAction(subject app.Subject, act app.Action, input string) tea.Cmd {
	return tea.Batch(c.notify("Running “"+act.Label+"”…", false), c.actions.run(subject, act, input))
}

func (c *controller) applyActionDone(msg actionDoneMsg) tea.Cmd {
	if msg.err != nil {
		return c.notify(firstLine(msg.err.Error()), true)
	}
	if text := firstLine(msg.message); text != "" {
		return c.notify(text, false)
	}
	return c.notify("Ran “"+msg.label+"”.", false)
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(line)
}
