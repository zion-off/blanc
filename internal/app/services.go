package app

import "log/slog"

type Services struct {
	Lists    *Lists
	Items    *Items
	Statuses *Statuses
	Changes  ChangeFeed
}

func NewServices(st Store, clock Clock, log *slog.Logger, opts ...Option) *Services {
	o := resolveOptions(opts)
	rec := NewRecorder(clock, o.author, o.sink)
	statuses := NewStatuses(st.Statuses(), rec, log)
	lists := NewLists(st.Lists(), rec, log)
	return &Services{
		Lists:    lists,
		Items:    NewItems(st.Items(), st.Lists(), statuses, rec, log),
		Statuses: statuses,
		Changes:  st.Changes(),
	}
}
