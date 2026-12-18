package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

const toastDuration = 4 * time.Second

type toaster struct {
	text  string
	isErr bool
	seq   int
}

func (t *toaster) show(text string, isErr bool) tea.Cmd {
	t.seq++
	t.text, t.isErr = text, isErr
	seq := t.seq
	return tea.Tick(toastDuration, func(time.Time) tea.Msg { return toastExpiredMsg{seq: seq} })
}

func (t *toaster) expire(seq int) {
	if seq == t.seq {
		t.text = ""
	}
}

func (t *toaster) current() (string, bool) { return t.text, t.isErr }
