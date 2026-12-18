package cli

import (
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
