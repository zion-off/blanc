package tui

import (
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
)

const toastDuration = 4 * time.Second

type toaster struct {
	text    string
	isErr   bool
	seq     int
	running []*runningNotice
	touched int
}

type runningNotice struct {
	label   string
	text    string
	touched int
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

func (t *toaster) startRunning(label string) *runningNotice {
	t.text = ""
	n := &runningNotice{label: label, text: "Running “" + label + "”…"}
	t.running = append(t.running, n)
	t.touch(n)
	return n
}

func (t *toaster) report(n *runningNotice, progress string) {
	n.text = n.label + ": " + progress
	t.touch(n)
}

func (t *toaster) touch(n *runningNotice) {
	t.touched++
	n.touched = t.touched
}

func (t *toaster) stopRunning(n *runningNotice) {
	t.running = slices.DeleteFunc(t.running, func(r *runningNotice) bool { return r == n })
}

func (t *toaster) current() (string, bool) {
	if t.text != "" || len(t.running) == 0 {
		return t.text, t.isErr
	}
	newest := slices.MaxFunc(t.running, func(a, b *runningNotice) int { return a.touched - b.touched })
	return newest.text, false
}
