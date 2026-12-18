package tui

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/zion-off/blanc/internal/domain"
)

type listFinder interface {
	Find(ctx context.Context, ref string) (domain.List, error)
}

type resolvedView struct {
	ids      []int64
	maxID    int64
	follow   bool
	warnings []string
}

func (s ViewSpec) isAll() bool {
	return s.All || (len(s.Lists) == 0 && strings.TrimSpace(s.Maximized) == "")
}

func resolveView(ctx context.Context, finder listFinder, spec ViewSpec, lists []domain.ListSummary, log *slog.Logger) resolvedView {
	var out resolvedView
	find := func(ref string) (int64, bool) {
		ref = strings.TrimSpace(ref)
		l, err := finder.Find(ctx, ref)
		if err != nil {
			out.warnings = append(out.warnings, fmt.Sprintf("list %q not found; skipped", ref))
			log.Warn("view refers to an unknown list", "view", spec.Name, "ref", ref, "error", err)
			return 0, false
		}
		if l.Archived {
			out.warnings = append(out.warnings, fmt.Sprintf("list %q is archived; skipped", ref))
			log.Warn("view refers to an archived list", "view", spec.Name, "ref", ref)
			return 0, false
		}
		return l.ID, true
	}
	if spec.isAll() {
		out.follow = true
		for _, l := range lists {
			out.ids = append(out.ids, l.ID)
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
