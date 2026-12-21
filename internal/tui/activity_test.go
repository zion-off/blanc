package tui

import (
	"strings"
	"testing"
	"time"
)

var liveActivity = ActivitySettings{Show: true, LiveWithin: 10 * time.Minute, Fade: true}

func activityHarness(t *testing.T, a ActivitySettings, height int, be *fakeBackend) *harness {
	t.Helper()
	return newHarnessWith(t, be, harnessOpts{activity: a, width: 150, height: height})
}

func (h *harness) tickActivityAt(after time.Duration) {
	h.t.Helper()
	h.clock = testTime.Add(after)
	h.send(activityTickMsg{})
}

func (h *harness) activityColor() string {
	h.t.Helper()
	return h.foregroundAt("Updated")
}

func TestActivity_TheFooterOfACardShowsHowLongAgoItChanged(t *testing.T) {
	h := activityHarness(t, liveActivity, 36, threeLists())
	h.tickActivityAt(3 * time.Minute)
	h.requireText("Updated 3m ago")
	h.tickActivityAt(2 * time.Hour)
	h.requireText("Updated 2h ago")
}

func TestActivity_IsNotShownWhenSwitchedOff(t *testing.T) {
	off := liveActivity
	off.Show = false
	h := activityHarness(t, off, 36, threeLists())
	h.tickActivityAt(time.Minute)
	if h.contains("Updated") {
		t.Fatalf("the footer shows the activity although it is switched off:\n%s", h.screen())
	}
}

func TestActivity_ANewestItemChangeCountsAsTheChangeOfTheList(t *testing.T) {
	be := threeLists()
	be.items[0].UpdatedAt = testTime.Add(5 * time.Minute)
	h := activityHarness(t, liveActivity, 36, be)
	h.tickActivityAt(8 * time.Minute)
	h.requireText("Updated 3m ago")
}

func TestActivity_AListThatChangedRecentlyFadesBetweenTheLiveAndTheDimColor(t *testing.T) {
	h := activityHarness(t, liveActivity, 36, threeLists())
	th := h.m.th
	steps := []struct {
		after time.Duration
		level float64
	}{{0, 1}, {250 * time.Millisecond, 0.5}, {500 * time.Millisecond, 0.5}, {time.Second, 0}, {1500 * time.Millisecond, 0.5}, {2 * time.Second, 1}}
	seen := map[string]bool{}
	for _, step := range steps {
		h.tickActivityAt(step.after)
		got := h.activityColor()
		seen[got] = true
		switch step.level {
		case 1:
			if want := foreground(th, th.live); got != want {
				t.Errorf("color after %v = %s, want the live color %s", step.after, got, want)
			}
		case 0:
			if want := foreground(th, th.dim); got != want {
				t.Errorf("color after %v = %s, want the dim color %s", step.after, got, want)
			}
		default:
			if got == foreground(th, th.live) || got == foreground(th, th.dim) {
				t.Errorf("color after %v = %s, want a color between the live and the dim color", step.after, got)
			}
		}
	}
	if len(seen) < 4 {
		t.Errorf("only %d distinct colors over a whole cycle, want a gradual fade", len(seen))
	}
}

func TestActivity_TheFadeIsSmoothFromOneFrameToTheNext(t *testing.T) {
	h := activityHarness(t, liveActivity, 36, threeLists())
	previous := -1.0
	for step := 0; step <= 10; step++ {
		h.tickActivityAt(time.Duration(step) * activityPulsePeriod / 20)
		level := h.m.ctl.activity.level
		if previous >= 0 && previous-level > 0.25 {
			t.Fatalf("the level fell from %.2f to %.2f in one frame", previous, level)
		}
		if level > previous && previous >= 0 {
			t.Fatalf("the level rose from %.2f to %.2f in the first half of the cycle", previous, level)
		}
		previous = level
	}
}

func TestActivity_ALiveListStaysLitWithoutFading(t *testing.T) {
	steady := liveActivity
	steady.Fade = false
	h := activityHarness(t, steady, 36, threeLists())
	live := foreground(h.m.th, h.m.th.live)
	for range 4 {
		h.tickActivityAt(time.Minute)
		if got := h.activityColor(); got != live {
			t.Fatalf("color = %s, want the live color %s on every tick", got, live)
		}
	}
}

func TestActivity_AListIsNoLongerLiveAfterTheThreshold(t *testing.T) {
	h := activityHarness(t, liveActivity, 36, threeLists())
	dim := foreground(h.m.th, h.m.th.dim)
	for range 4 {
		h.tickActivityAt(11 * time.Minute)
		if got := h.activityColor(); got != dim {
			t.Fatalf("color = %s, want the dim color %s past the threshold", got, dim)
		}
	}
}

func TestActivity_AZeroThresholdHighlightsNothing(t *testing.T) {
	none := liveActivity
	none.LiveWithin = 0
	h := activityHarness(t, none, 36, threeLists())
	dim := foreground(h.m.th, h.m.th.dim)
	h.tickActivityAt(0)
	if got := h.activityColor(); got != dim {
		t.Fatalf("color = %s, want dim with a zero threshold", got)
	}
}

func TestActivity_TheLiveColorCanBeChanged(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{
		activity: ActivitySettings{Show: true, LiveWithin: 10 * time.Minute},
		colors:   map[string]map[string]string{"dark": {"live": "#ff00ff"}},
	})
	h.tickActivityAt(time.Minute)
	if got, want := h.activityColor(), foreground(h.m.th, h.m.th.live); got != want || got != "255;0;255" {
		t.Fatalf("color = %s, want the configured magenta (%s)", got, want)
	}
}

func TestActivity_SharesTheFooterWithTheHiddenItemCount(t *testing.T) {
	be := newFakeBackend()
	be.seedList("Many", "i1", "i2", "i3", "i4", "i5", "i6", "i7", "i8", "i9", "i10", "i11", "i12")
	h := activityHarness(t, liveActivity, 14, be)
	h.tickActivityAt(time.Minute)
	row := splitLines(h.screen())[h.rowOf("＋ Add item")]
	if !strings.Contains(row, "more") || !strings.Contains(row, "Updated 1m ago") {
		t.Fatalf("footer = %q, want the hidden count and the activity", row)
	}
}

func TestActivity_ShortensItsLabelWhenTheFooterIsNarrow(t *testing.T) {
	h := activityHarness(t, liveActivity, 36, threeLists())
	h.tickActivityAt(3 * time.Minute)
	view := &cardView{t: h.m.th, c: h.m.ws.focused(), now: h.clock, activity: h.m.ctl.activity}
	for room, want := range map[int]string{20: "Updated 3m ago", 14: "Updated 3m ago", 13: "3m ago", 6: "3m ago", 5: ""} {
		if got := view.activityLabel(view.c.lastActivity(), room); got != want {
			t.Errorf("label for room %d = %q, want %q", room, got, want)
		}
	}
}

func TestActivity_TheClockOnlyRunsWhenTheActivityIsShown(t *testing.T) {
	if newActivityClock(ActivitySettings{AutoHideAfterDays: 1}).start() != nil {
		t.Error("a hidden activity started a clock")
	}
	if newActivityClock(liveActivity).start() == nil {
		t.Error("a shown activity did not start a clock")
	}
}
