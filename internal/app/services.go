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
	statuses := NewStatuses(st.Statuses(), clock, o.sink, log)
	lists := NewLists(st.Lists(), clock, o.sink, log)
	return &Services{
		Lists:    lists,
		Items:    NewItems(st.Items(), st.Lists(), statuses, clock, o.sink, log),
		Statuses: statuses,
		Changes:  st.Changes(),
	}
}
