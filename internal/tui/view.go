package tui

import (
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"

	"github.com/zion-off/blanc/internal/domain"
)

type resolvedView struct {
	ids      []int64
	maxID    int64
	follow   bool
	warnings []string
}

func (s ViewSpec) isAll() bool {
	return s.All || (len(s.Lists) == 0 && strings.TrimSpace(s.Maximized) == "")
}

// resolveView finds the lists a view names among the lists already read,
// the way the command line finds a list: by id when the reference is all
// digits, otherwise by name, ignoring case.
func resolveView(spec ViewSpec, summaries []domain.ListSummary, log *slog.Logger) resolvedView {
	var out resolvedView
	find := func(ref string) (int64, bool) {
		ref = strings.TrimSpace(ref)
		l, ok := lookupList(summaries, ref)
		switch {
		case !ok:
			out.warnings = append(out.warnings, fmt.Sprintf("list %q not found; skipped", ref))
			log.Warn("view refers to an unknown list", "view", spec.Name, "ref", ref)
			return 0, false
		case l.Archived:
			out.warnings = append(out.warnings, fmt.Sprintf("list %q is archived; skipped", ref))
			log.Warn("view refers to an archived list", "view", spec.Name, "ref", ref)
			return 0, false
		}
		return l.ID, true
	}
	if spec.isAll() {
		out.follow = true
		for _, l := range summaries {
			if !l.Archived {
				out.ids = append(out.ids, l.ID)
			}
		}
	} else {
		for _, ref := range spec.Lists {
			if id, ok := find(ref); ok && !slices.Contains(out.ids, id) {
				out.ids = append(out.ids, id)
			}
		}
	}
	if strings.TrimSpace(spec.Maximized) != "" {
		if id, ok := find(spec.Maximized); ok {
			out.maxID = id
			if !slices.Contains(out.ids, id) {
				out.ids = append(out.ids, id)
			}
		}
	}
	log.Info("view resolved", "view", spec.Name, "follow", out.follow, "lists", len(out.ids), "maximized", out.maxID, "skipped", len(out.warnings))
	return out
}

func lookupList(summaries []domain.ListSummary, ref string) (domain.ListSummary, bool) {
	if domain.IsDigits(ref) {
		if id, err := strconv.ParseInt(ref, 10, 64); err == nil {
			i := slices.IndexFunc(summaries, func(l domain.ListSummary) bool { return l.ID == id })
			if i < 0 {
				return domain.ListSummary{}, false
			}
			return summaries[i], true
		}
	}
	i := slices.IndexFunc(summaries, func(l domain.ListSummary) bool { return strings.EqualFold(l.Name, ref) })
	if i < 0 {
		return domain.ListSummary{}, false
	}
	return summaries[i], true
}
