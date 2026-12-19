package tui

import (
	"testing"

	"github.com/zion-off/blanc/internal/app"
)

func TestNotices_ShowEveryRefusalOnOneLine(t *testing.T) {
	h := newCheckedHarness(t, harnessOpts{})
	h.keys("D")
	h.submitAnswered(app.Verdict{Refusals: []app.Refusal{{Source: "claude", Reason: "Session abc has ended"}, {Source: "ci", Reason: "Checks are running"}}}, "y")
	if got, want := h.notice(), "claude refused: Session abc has ended · ci refused: Checks are running"; got != want {
		t.Errorf("notice = %q, want %q", got, want)
	}
	if lines := len(splitLines(h.screen())); lines != h.m.h {
		t.Errorf("the frame has %d lines on a %d-line terminal", lines, h.m.h)
	}
}

func TestNotices_SayWhenAChangeWasSavedWithoutAPluginsCheck(t *testing.T) {
	cases := []struct {
		name     string
		failures []app.FailedCheck
		notice   string
	}{
		{"one plugin", []app.FailedCheck{{Source: "claude", Reason: "timed out after 5s"}},
			"Saved without claude's check: timed out after 5s"},
		{"two plugins", []app.FailedCheck{{Source: "claude", Reason: "timed out after 5s"}, {Source: "ci", Reason: "exited with status 1"}},
			"Saved without claude's check: timed out after 5s · ci's check: exited with status 1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newCheckedHarness(t, harnessOpts{})
			h.keys("D")
			h.submitAnswered(app.Verdict{Failures: tc.failures}, "y")
			h.await(is[loadedMsg])
			h.requireText(tc.notice)
			if h.contains("Item deleted") {
				t.Error("the usual notice hid the failed check")
			}
			if h.contains("w1") {
				t.Errorf("the item was not deleted:\n%s", h.screen())
			}
		})
	}
}
