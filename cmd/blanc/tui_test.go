package main

import (
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/config"
	"github.com/zion-off/blanc/internal/tui"
)

func TestActivitySettings_CarryTheConfiguredActivity(t *testing.T) {
	got := activitySettings(config.Activity{Show: true, LiveWithin: 2 * time.Minute, Fade: true, AutoHideAfterDays: 3})
	want := tui.ActivitySettings{Show: true, LiveWithin: 2 * time.Minute, Fade: true, AutoHideAfterDays: 3}
	if got != want {
		t.Errorf("activity settings = %+v, want %+v", got, want)
	}
}
