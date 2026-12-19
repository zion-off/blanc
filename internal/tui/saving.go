package tui

import (
	"errors"
	"image/color"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/app"
)

const savingLabel = "Saving…"

type gate int

const (
	gateOpen gate = iota
	gateShut
	gateCancelled
)

type saveState struct {
	job     *job
	shown   bool
	report  app.Report
	err     error
	lined   bool
	onSaved func()
}

type saver interface {
	saving() *saveState
}

func admitted(s *saveState, msg tea.Msg, onCancel func()) bool {
	switch s.gate(msg) {
	case gateShut:
		return false
	case gateCancelled:
		onCancel()
		return false
	}
	return true
}

func (s *saveState) busy() bool { return s.job != nil }

func (s *saveState) showing() bool { return s.busy() && s.shown }

func (s *saveState) submit(start func() tea.Cmd) (cmd tea.Cmd, closeNow bool) {
	cmd = start()
	return cmd, !s.busy()
}

func (s *saveState) gate(msg tea.Msg) gate {
	key, isKey := msg.(tea.KeyPressMsg)
	_, isPaste := msg.(tea.PasteMsg)
	switch {
	case !s.busy():
		if isKey || isPaste {
			s.err = nil
		}
		return gateOpen
	case isKey && isCancelKey(key):
		s.cancel()
		return gateCancelled
	}
	return gateShut
}

func (s *saveState) started(j *job) tea.Cmd {
	s.job, s.shown, s.report, s.err = j, false, app.Report{}, nil
	return tea.Batch(j.graceTick(), j.nextReport())
}

func (s *saveState) graced(j *job) {
	if s.job == j {
		s.shown, s.lined = true, true
	}
}

func (s *saveState) reported(j *job) tea.Cmd {
	if s.job != j {
		return nil
	}
	s.report = j.progress.Newest()
	return j.nextReport()
}

func (s *saveState) finished(j *job, err error) (errorShown bool) {
	if s.job != j {
		return false
	}
	s.job = nil
	if err != nil {
		s.fail(err)
		return true
	}
	s.onSaved()
	return false
}

func (s *saveState) cancel() {
	if s.job != nil {
		s.job.cancel()
		s.job = nil
	}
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
	switch {
	case s.err != nil:
		return s.failure(), th.blocked
	case s.showing():
		return savingText(s.report), th.dim
	}
	return "", nil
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

func savingText(r app.Report) string {
	if r.Text == "" {
		return savingLabel
	}
	return savingLabel + " " + r.String()
}
