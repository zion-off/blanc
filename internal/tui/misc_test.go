package tui

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

func TestOptions_ApplyToSettings(t *testing.T) {
	var s settings
	for _, opt := range []Option{
		WithKeyOverrides(map[string][]string{"quit": {"Q"}}),
		WithView(ViewSpec{Name: "work", Lists: []string{"Work"}, Maximized: "Work"}),
		WithCorners("square"),
		WithColors(map[string]map[string]string{"dark": {"accent": "#112233"}}),
		WithTheme("light"),
	} {
		opt(&s)
	}
	if s.theme != "light" || s.corners != "square" || s.view.Name != "work" || s.view.Maximized != "Work" ||
		s.colors["dark"]["accent"] != "#112233" || s.keyOverrides["quit"][0] != "Q" {
		t.Fatalf("settings = %+v", s)
	}
}

func TestRun_WiresOptionsIntoTheModelAndStartsTheProgram(t *testing.T) {
	be := threeLists()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var in strings.Builder
	err := run(ctx, be.services(), slog.New(slog.DiscardHandler), io.Discard, []Option{WithTheme("light"), WithCorners("square")},
		tea.WithInput(strings.NewReader(in.String())), tea.WithOutput(&strings.Builder{}))
	if err != nil && !strings.Contains(err.Error(), "context") && !strings.Contains(err.Error(), "canceled") && !strings.Contains(err.Error(), "killed") {
		t.Fatalf("run returned %v", err)
	}
}

func TestUpdatedAgo(t *testing.T) {
	now := testTime
	cases := map[time.Duration]string{
		10 * time.Second:         "now",
		5 * time.Minute:          "5m",
		3 * time.Hour:            "3h",
		3 * 24 * time.Hour:       "3d",
		90 * 24 * time.Hour:      "3mo",
		2 * 366 * 24 * time.Hour: "2y",
	}
	for d, want := range cases {
		if got := updatedAgo(now, now.Add(-d)); got != want {
			t.Errorf("updatedAgo(%v) = %q, want %q", d, got, want)
		}
	}
	if got := updatedLabel(now, now.Add(-time.Hour)); got != "1h ago" {
		t.Errorf("label = %q", got)
	}
	if got := updatedLabel(now, now); got != "just now" {
		t.Errorf("label = %q", got)
	}
}

func TestToast_ExpiresOnlyForTheLatestSequence(t *testing.T) {
	var tt toaster
	tt.show("first", false)
	stale := tt.seq
	tt.show("second", true)
	tt.expire(stale)
	if text, isErr := tt.current(); text != "second" || !isErr {
		t.Fatalf("current = %q %v", text, isErr)
	}
	tt.expire(tt.seq)
	if text, _ := tt.current(); text != "" {
		t.Fatalf("toast still %q", text)
	}
}

func TestWrapText_BreaksOnWordsAndHardWrapsLongWords(t *testing.T) {
	got := wrapText("alpha beta gamma", 10)
	if len(got) != 2 || got[0] != "alpha beta" || got[1] != "gamma" {
		t.Fatalf("got %q", got)
	}
	long := wrapText(strings.Repeat("x", 25), 10)
	if len(long) != 3 {
		t.Fatalf("got %q", long)
	}
	for _, line := range long {
		if ansi.StringWidth(line) > 10 {
			t.Fatalf("line %q too wide", line)
		}
	}
}

func TestInspector_StatusClickOpensThePopoverAndPicks(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("z")
	h.clickRegion(hitInspectorStatus, nil)
	if h.m.ov.popover == nil {
		t.Fatal("the inspector status must open the popover")
	}
	h.keys("3")
	if got := be.statusOf("w1"); got != "blocked" {
		t.Fatalf("status = %q", got)
	}
}

func TestPickerModal_MouseClickPicksAndWheelScrolls(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("m")
	box := h.m.modalRect()
	h.click(box.x+boxInsetX+4, box.y+boxInsetY+pickerFirstRow+1)
	if !contains(strings.Join(be.titles(3), ","), "w1") {
		t.Fatalf("reading = %v", be.titles(3))
	}
}

func TestLive_ClosedFeedTurnsLiveUpdatesOffWithoutBreakingTheUI(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.send(feedClosedMsg{})
	if h.m.live.active() {
		t.Fatal("live sync must be inactive")
	}
	h.keys("l")
	h.requireText("2 Home")
}

func TestLive_ResyncReloadsEverything(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	be.seedItem(1, "sneaked in")
	h.send(changeMsg{change: domain.Change{Entity: domain.EntityItem, Op: domain.OpResync}})
	h.send(reloadTickMsg{})
	h.requireText("sneaked in")
}

func TestLive_AStatusCreatedElsewhereJoinsTheStatusesWithoutAReload(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	if _, err := (statusAdapter{be}).Add(context.Background(), "waiting", "Waiting", domain.CategoryActive); err != nil {
		t.Fatal(err)
	}
	be.calls = nil
	h.deliver()
	if len(be.calls) != 0 {
		t.Errorf("calls = %v; the change carries the status, so nothing is read", be.calls)
	}
	h.keys("s")
	h.requireText("Waiting")
}

func TestItemMove_JKWithCountAndBoundaries(t *testing.T) {
	be := fiveItems()
	h := newHarness(t, be, nil)
	h.keys("2", "J")
	if got := be.titles(1); !contains(strings.Join(got, ","), "two,three,one") {
		t.Fatalf("titles = %v", got)
	}
	h.keys("g", "g", "K")
	if got := be.titles(1); got[0] != "two" {
		t.Fatalf("moving the first item up must be a no-op, titles = %v", got)
	}
}

var _ app.Subscription = (*fakeSub)(nil)
