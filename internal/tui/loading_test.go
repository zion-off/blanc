package tui

import (
	"testing"

	"github.com/zion-off/blanc/internal/app"
)

func TestLoadingRows_EndWithTheNewestReport(t *testing.T) {
	cases := []struct {
		name string
		open func(h *harness)
		want string
	}{
		{"assign dialog", func(h *harness) { h.keys("A") }, "Loading… claude: Looking up sessions"},
		{"inspector assignee", func(h *harness) {
			h.m.ws.split.width = 80
			h.keys("z", "A")
		}, "Loading… claude: Looking up sessions"},
		{"actions picker", func(h *harness) { h.step(h.pressForLoadingPicker("p")) }, "Loading… Sending the brief"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			be := slowActions(openAction)
			be.actions.listProgress = []app.Report{{Source: "claude", Text: "Checking session abc"}, {Source: "claude", Text: "Sending the brief"}}
			be.assignees.stream(app.SuggestionUpdate{Loading: true, Progress: app.Report{Source: "claude", Text: "Looking up sessions"}})
			h := newHarnessWith(t, be, harnessOpts{width: 160, height: 40})
			h.requireText("w1")
			tc.open(h)
			h.requireText(tc.want)
		})
	}
}
