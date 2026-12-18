package tui

import (
	"image/color"
	"testing"

	"github.com/zion-off/blanc/internal/domain"
)

func sameColor(a, b color.Color) bool {
	ar, ag, ab, aa := a.RGBA()
	br, bg, bb, ba := b.RGBA()
	return ar == br && ag == bg && ab == bb && aa == ba
}

func TestStatusColor_FollowsCategoryWithAccentsForBlockedAndInReview(t *testing.T) {
	custom := func(key string, cat domain.Category) domain.Status {
		s, err := domain.NewStatus(key, key, cat)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	for _, mode := range []string{themeDark, themeLight} {
		th := newTheme(mode, nil, cornersSquare)
		if sameColor(th.open, th.closed) {
			t.Fatalf("%s: open and closed share a color", mode)
		}
		token := map[string]color.Color{"open": th.open, "prog": th.prog, "review": th.review, "blocked": th.blocked, "closed": th.closed}
		want := map[string]string{
			domain.StatusTodo:       "open",
			domain.StatusInProgress: "prog",
			domain.StatusBlocked:    "blocked",
			domain.StatusDone:       "closed",
			domain.StatusCancelled:  "closed",
		}
		for _, s := range domain.BuiltinStatuses() {
			if got := th.statusColor(s); !sameColor(got, token[want[s.Key]]) {
				t.Errorf("%s: %s uses a color other than %s", mode, s.Key, want[s.Key])
			}
		}
		for _, c := range []struct {
			status domain.Status
			want   string
		}{
			{custom("in-review", domain.CategoryActive), "review"},
			{custom("someday", domain.CategoryActive), "prog"},
			{custom("shipped", domain.CategoryOpen), "open"},
			{custom("archived", domain.CategoryClosed), "closed"},
		} {
			if got := th.statusColor(c.status); !sameColor(got, token[c.want]) {
				t.Errorf("%s: custom %s (%s) uses a color other than %s", mode, c.status.Key, c.status.Category, c.want)
			}
		}
	}
}
