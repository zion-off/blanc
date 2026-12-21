package app

import (
	"log/slog"
	"time"
)

type Services struct {
	Lists      *Lists
	Items      *Items
	Statuses   *Statuses
	Assignees  *Assignees
	Retention  *Retention
	Sweeper    *Sweeper
	Actions    ActionProvider
	CheckLimit func() time.Duration
	Changes    ChangeFeed
}

func NewServices(st Store, clock Clock, log *slog.Logger, opts ...Option) *Services {
	o := resolveOptions(opts)
	rec := NewRecorder(clock, o.author, o.sink).checkedBy(o.checker)
	statuses := NewStatuses(st.Statuses(), rec, log)
	lists := NewLists(st.Lists(), rec, log)
	items := NewItems(st.Items(), statuses, rec, log)
	return &Services{
		Lists:      lists,
		Items:      items,
		Statuses:   statuses,
		Assignees:  NewAssignees(st.Lists(), st.Items(), o.suggestions, rec, log),
		Retention:  NewRetention(st.Retention(), rec, log),
		Sweeper:    NewSweeper(st.Retention(), st.Retention(), st.Lists(), o.sweeps, rec, log),
		Actions:    o.actions,
		CheckLimit: o.limit,
		Changes:    st.Changes(),
	}
}
