package tui

import (
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/app"
)

type job struct {
	reportFeed
	op       string
	owner    saveOwner
	stop     chan struct{}
	stopOnce sync.Once
}

type reporter interface {
	reported(j *job) tea.Cmd
}

type jobGraceMsg struct{ job *job }

type jobReportMsg struct {
	job *job
	to  reporter
}

func newJob(op string, owner saveOwner) *job {
	return &job{reportFeed: newReportFeed(), op: op, owner: owner, stop: make(chan struct{})}
}

func (j *job) cancel() { j.stopOnce.Do(func() { close(j.stop) }) }

func (j *job) finish(err error) (errorShown bool) { return j.owner != nil && j.owner.finished(j, err) }

func (j *job) grace() { j.owner.graced(j) }

func (j *job) graceTick() tea.Cmd {
	return tea.Tick(app.LoadingGrace, func(time.Time) tea.Msg { return jobGraceMsg{job: j} })
}

func (j *job) nextReport(to reporter) tea.Cmd {
	return j.next(func(app.Report) tea.Msg { return jobReportMsg{job: j, to: to} })
}
