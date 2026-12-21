package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/pflag"

	"github.com/zion-off/blanc/internal/domain"
)

type jsonFlag struct {
	JSON bool
}

func (j *jsonFlag) bindJSON(fs *pflag.FlagSet) {
	fs.BoolVar(&j.JSON, "json", false, "print JSON")
}

type placementFlags struct {
	top, bottom bool
	before      int64
	after       int64
}

func (p *placementFlags) bind(fs *pflag.FlagSet, withBottom bool) {
	fs.BoolVar(&p.top, "top", false, "place at the top of the list")
	if withBottom {
		fs.BoolVar(&p.bottom, "bottom", false, "place at the bottom of the list")
	}
	fs.Int64Var(&p.before, "before", 0, "place before item `ID`")
	fs.Int64Var(&p.after, "after", 0, "place after item `ID`")
}

func (p *placementFlags) resolve() (domain.Placement, bool, error) {
	var chosen []domain.Placement
	if p.top {
		chosen = append(chosen, domain.PlaceTop())
	}
	if p.bottom {
		chosen = append(chosen, domain.PlaceBottom())
	}
	if p.before != 0 {
		chosen = append(chosen, domain.PlaceBefore(p.before))
	}
	if p.after != 0 {
		chosen = append(chosen, domain.PlaceAfter(p.after))
	}
	switch len(chosen) {
	case 0:
		return domain.PlaceBottom(), false, nil
	case 1:
		return chosen[0], true, nil
	}
	return domain.Placement{}, false, usagef("choose only one of --top, --bottom, --before and --after")
}

type metaFlags struct {
	set []string
}

func (m *metaFlags) bind(fs *pflag.FlagSet) {
	fs.StringArrayVar(&m.set, "meta", nil, "set metadata `KEY=VALUE` (repeatable)")
}

func (m *metaFlags) values() (domain.Meta, error) {
	values := make(domain.Meta, len(m.set))
	for _, pair := range m.set {
		key, value, ok := strings.Cut(pair, "=")
		if !ok || key == "" {
			return nil, usagef("--meta %q must look like KEY=VALUE", pair)
		}
		values[key] = value
	}
	return values, nil
}

type metaEditFlags struct {
	metaFlags
	unset []string
}

func (m *metaEditFlags) bind(fs *pflag.FlagSet) {
	m.metaFlags.bind(fs)
	fs.StringArrayVar(&m.unset, "unset-meta", nil, "remove metadata `KEY` (repeatable)")
}

func (m *metaEditFlags) patch() (domain.MetaPatch, error) {
	set, err := m.values()
	if err != nil {
		return domain.MetaPatch{}, err
	}
	return domain.MetaPatch{Set: set, Unset: m.unset}, nil
}

// switchFlag is a flag that takes on or off.
type switchFlag struct {
	on  bool
	set bool
}

func (s *switchFlag) String() string {
	if !s.set {
		return ""
	}
	if s.on {
		return "on"
	}
	return "off"
}

func (s *switchFlag) Set(value string) error {
	switch value {
	case "on":
		s.on = true
	case "off":
		s.on = false
	default:
		return fmt.Errorf("%q is neither on nor off", value)
	}
	s.set = true
	return nil
}

func (s *switchFlag) Type() string { return "on|off" }

// value returns the switch's state, or nil when the flag was not given.
func (s *switchFlag) value() *bool {
	if !s.set {
		return nil
	}
	on := s.on
	return &on
}
