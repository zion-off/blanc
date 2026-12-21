package cli

import (
	"slices"
	"strings"
)

type Factory func() Command

type Registry struct {
	factories []Factory
}

func NewRegistry(factories ...Factory) *Registry {
	return &Registry{factories: factories}
}

func (r *Registry) Register(f Factory) {
	r.factories = append(r.factories, f)
}

func (r *Registry) all() []*bound {
	commands := make([]*bound, len(r.factories))
	for i, f := range r.factories {
		commands[i] = bindCommand(f())
	}
	return commands
}

func (r *Registry) resolve(args []string) (*bound, []string) {
	var best *bound
	for _, b := range r.all() {
		words := b.words()
		if len(args) >= len(words) && slices.Equal(args[:len(words)], words) {
			if best == nil || len(words) > len(best.words()) {
				best = b
			}
		}
	}
	if best == nil {
		return nil, args
	}
	return best, args[len(best.words()):]
}

func (r *Registry) group(name string) []*bound {
	var members []*bound
	for _, b := range r.all() {
		if words := b.words(); len(words) > 1 && words[0] == name {
			members = append(members, b)
		}
	}
	return members
}

func (r *Registry) find(name string) *bound {
	for _, b := range r.all() {
		if strings.Join(b.words(), " ") == name {
			return b
		}
	}
	return nil
}

func DefaultRegistry() *Registry {
	return NewRegistry(
		func() Command { return &listLs{} },
		func() Command { return &listAdd{} },
		func() Command { return &listEdit{} },
		func() Command { return &listArchive{} },
		func() Command { return &listUnarchive{} },
		func() Command { return &listRm{} },
		func() Command { return &actionsLs{of: listSubjects{}} },
		func() Command { return &actionRun{of: listSubjects{}} },
		func() Command { return &itemLs{} },
		func() Command { return &itemAdd{} },
		func() Command { return &itemShow{} },
		func() Command { return &itemEdit{} },
		func() Command { return &itemDone{} },
		func() Command { return &itemReopen{} },
		func() Command { return &itemSetStatus{} },
		func() Command { return &itemMv{} },
		func() Command { return &itemRm{} },
		func() Command { return &actionsLs{of: itemSubjects{}} },
		func() Command { return &actionRun{of: itemSubjects{}} },
		func() Command { return &statusLs{} },
		func() Command { return &statusAdd{} },
		func() Command { return &statusRm{} },
		func() Command { return &retentionShow{} },
		func() Command { return &retentionSet{} },
		func() Command { return &watch{} },
		func() Command { return &configShow{} },
		func() Command { return &keys{} },
		func() Command { return &pluginsLs{} },
		func() Command { return &pluginsInstall{} },
		func() Command { return &pluginsUpdate{} },
		func() Command { return &pluginsEnable{} },
		func() Command { return &pluginsDisable{} },
		func() Command { return &update{} },
	)
}
