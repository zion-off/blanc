package tui

import (
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/app"
)

type job struct {
	op       string
	owner    *saveState
	progress *app.Progress
	stop     chan struct{}
	stopOnce sync.Once
	done     chan struct{}
}

type jobGraceMsg struct{ job *job }

type jobReportMsg struct{ job *job }

func newJob(op string, owner *saveState) *job {
	return &job{op: op, owner: owner, progress: app.NewProgress(), stop: make(chan struct{}), done: make(chan struct{})}
}

func (j *job) cancel() { j.stopOnce.Do(func() { close(j.stop) }) }

func (j *job) finish(err error) (errorShown bool) { return j.owner != nil && j.owner.finished(j, err) }

func (j *job) grace() { j.owner.graced(j) }

func (j *job) graceTick() tea.Cmd {
	return tea.Tick(app.LoadingGrace, func(time.Time) tea.Msg { return jobGraceMsg{job: j} })
}

func (j *job) nextReport() tea.Cmd {
	return func() tea.Msg {
		select {
		case <-j.progress.Fresh():
			return jobReportMsg{job: j}
		case <-j.done:
			return nil
		}
	}
}
