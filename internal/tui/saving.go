package tui

import (
	"errors"
	"image/color"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/app"
)

const (
	savingLabel = "Saving…"
	progressGap = "  "
)

type gate int

const (
	gateOpen gate = iota
	gateShut
	gateCancelled
)

type saveOwner interface {
	started(j *job) tea.Cmd
	graced(j *job)
	finished(j *job, err error) (errorShown bool)
}

// unmarked runs a save that marks nothing on its own.
type unmarked struct{}

func (unmarked) started(*job) tea.Cmd { return nil }

func (unmarked) graced(*job) {}

func (unmarked) finished(*job, error) bool { return false }

type saveGuard interface {
	gate(msg tea.Msg) gate
	cancel()
	whenSaved(fn func())
}

type saver interface {
	saving() saveGuard
}

func admitted(g saveGuard, msg tea.Msg, onCancel func()) bool {
	switch g.gate(msg) {
	case gateShut:
		return false
	case gateCancelled:
		onCancel()
		return false
	}
	return true
}

type pendingSave struct {
	job     *job
	shown   bool
	report  app.Report
	onSaved func()
}

func (s *pendingSave) busy() bool { return s.job != nil }

func (s *pendingSave) showing() bool { return s.busy() && s.shown }

func (s *pendingSave) whenSaved(fn func()) { s.onSaved = fn }

func (s *pendingSave) submit(start func() tea.Cmd) (cmd tea.Cmd, closeNow bool) {
	cmd = start()
	return cmd, !s.busy()
}

func (s *pendingSave) gate(msg tea.Msg) gate {
	switch key, isKey := msg.(tea.KeyPressMsg); {
	case !s.busy():
		return gateOpen
	case isKey && isCancelKey(key):
		s.cancel()
		return gateCancelled
	}
	return gateShut
}

func (s *pendingSave) started(j *job) tea.Cmd {
	s.job, s.shown, s.report = j, false, app.Report{}
	return tea.Batch(j.graceTick(), j.nextReport(s))
}

func (s *pendingSave) graced(j *job) {
	if s.job == j {
		s.shown = true
	}
}

func (s *pendingSave) reported(j *job) tea.Cmd {
	if s.job != j {
		return nil
	}
	s.report = j.progress.Newest()
	return j.nextReport(s)
}

func (s *pendingSave) settle(j *job) bool {
	if s.job != j {
		return false
	}
	s.job = nil
	return true
}

func (s *pendingSave) forget() { s.job = nil }

func (s *pendingSave) cancel() {
	if s.job != nil {
		s.job.cancel()
		s.job = nil
	}
}

func (s *pendingSave) progress() string {
	if !s.showing() {
		return ""
	}
	return savingText(s.report)
}

func savingText(r app.Report) string {
	if r.Text == "" {
		return savingLabel
	}
	return savingLabel + " " + r.String()
}

type saveState struct {
	pendingSave
	err   error
	lined bool
}

func (s *saveState) gate(msg tea.Msg) gate {
	_, isKey := msg.(tea.KeyPressMsg)
	_, isPaste := msg.(tea.PasteMsg)
	if !s.busy() && (isKey || isPaste) {
		s.err = nil
	}
	return s.pendingSave.gate(msg)
}

func (s *saveState) started(j *job) tea.Cmd {
	s.err = nil
	return s.pendingSave.started(j)
}

func (s *saveState) graced(j *job) {
	s.pendingSave.graced(j)
	s.lined = s.lined || s.showing()
}

func (s *saveState) finished(j *job, err error) (errorShown bool) {
	if !s.settle(j) {
		return false
	}
	if err != nil {
		s.fail(err)
		return true
	}
	s.onSaved()
	return false
}

func (s *saveState) reject(reason string) { s.fail(errors.New(reason)) }

func (s *saveState) fail(err error) { s.err, s.lined = err, true }

func (s *saveState) failure() string {
	if s.err == nil {
		return ""
	}
	return errorText(s.err)
}

func (s *saveState) line(th *theme) (string, color.Color) {
	if s.err != nil {
		return s.failure(), th.blocked
	}
	return s.progress(), th.dim
}

func (s *saveState) rows(th *theme, width int) ([]string, color.Color) {
	line, fg := s.line(th)
	var refused *app.RefusedError
	switch {
	case line == "":
		return nil, nil
	case s.err != nil && !errors.As(s.err, &refused):
		return wrapText(line, width), fg
	}
	return []string{fit(line, width)}, fg
}

func (s *saveState) note(th *theme, hint string) (string, color.Color) {
	if line, fg := s.line(th); line != "" {
		return line, fg
	}
	return hint, th.dim
}

func (s *saveState) noteLine(th *theme, hint string, width int) string {
	text, fg := s.note(th, hint)
	return th.onCard(fg, 0, fit(text, width))
}

func (s *saveState) noteRows() int {
	if s.lined {
		return 3
	}
	return 1
}

func (s *saveState) noteBlock(th *theme, width int) []string {
	if !s.lined {
		return []string{""}
	}
	return []string{"", s.noteLine(th, "", width), ""}
}

type noticeSave struct {
	pendingSave
}

func (s *noticeSave) finished(j *job, err error) (errorShown bool) {
	if s.settle(j) && err == nil {
		s.onSaved()
	}
	return false
}
