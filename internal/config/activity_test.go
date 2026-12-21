package config_test

import (
	"strings"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/config"
)

func TestActivity_DefaultsToShowingAListThatChangedInTheLastHalfHourFadingAndHidingAfterADay(t *testing.T) {
	cfg, err := config.Load(layered("/work", nil))
	if err != nil {
		t.Fatal(err)
	}
	want := config.Activity{Show: true, LiveWithin: 30 * time.Minute, Fade: true, AutoHideAfterDays: 1}
	if cfg.Activity != want {
		t.Errorf("activity = %+v, want %+v", cfg.Activity, want)
	}
}

func TestActivity_CanBeSetInTheUserFileAndOverriddenPerKeyByAProjectFile(t *testing.T) {
	files := map[string]string{
		userFile:                   "[activity]\nlive_within = \"2m\"\nfade = false\n",
		"/repo/.blanc/config.toml": "[activity]\nshow = false\nlive_within = \"30s\"\n",
	}
	cfg, err := config.Load(layered("/repo", files))
	if err != nil {
		t.Fatal(err)
	}
	want := config.Activity{Show: false, LiveWithin: 30 * time.Second, Fade: false, AutoHideAfterDays: 1}
	if cfg.Activity != want {
		t.Errorf("activity = %+v, want %+v", cfg.Activity, want)
	}
}

func TestActivity_ZeroSecondsHighlightsNothingAndIsNotAnError(t *testing.T) {
	cfg, err := config.Load(layered("/work", map[string]string{userFile: "[activity]\nlive_within = \"0s\"\n"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Activity.LiveWithin != 0 || !cfg.Activity.Show {
		t.Errorf("activity = %+v, want shown with a zero threshold", cfg.Activity)
	}
}

func TestActivity_BadThresholdsNameTheFileAndTheKey(t *testing.T) {
	for _, value := range []string{"ten minutes", "-5m", "10"} {
		t.Run(value, func(t *testing.T) {
			_, err := config.Load(layered("/work", map[string]string{userFile: "[activity]\nlive_within = \"" + value + "\"\n"}))
			if err == nil || !strings.Contains(err.Error(), "activity.live_within") || !strings.Contains(err.Error(), userFile) {
				t.Fatalf("err = %v, want one naming %s and activity.live_within", err, userFile)
			}
		})
	}
}

func TestActivity_AutoHideAfterDaysIsReadFromTheUserFileAndAProjectFileWins(t *testing.T) {
	files := map[string]string{userFile: "[activity]\nauto_hide_after_days = 3\n"}
	cfg, err := config.Load(layered("/work", files))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Activity.AutoHideAfterDays != 3 {
		t.Errorf("auto_hide_after_days = %d, want 3", cfg.Activity.AutoHideAfterDays)
	}
	files["/repo/.blanc/config.toml"] = "[activity]\nauto_hide_after_days = 0\n"
	cfg, err = config.Load(layered("/repo", files))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Activity.AutoHideAfterDays != 0 || len(cfg.Warnings) != 0 {
		t.Errorf("auto_hide_after_days = %d with warnings %v, want 0 from the project file", cfg.Activity.AutoHideAfterDays, cfg.Warnings)
	}
}

func TestActivity_BadAutoHideDaysNameTheFileAndTheKey(t *testing.T) {
	for _, value := range []string{"-1", "\"1d\"", "1.5"} {
		t.Run(value, func(t *testing.T) {
			_, err := config.Load(layered("/work", map[string]string{userFile: "[activity]\nauto_hide_after_days = " + value + "\n"}))
			if err == nil || !strings.Contains(err.Error(), userFile) || !strings.Contains(err.Error(), "auto_hide_after_days") {
				t.Fatalf("err = %v, want one naming %s and auto_hide_after_days", err, userFile)
			}
		})
	}
}

func TestColors_AcceptsTheLiveToken(t *testing.T) {
	cfg, err := config.Load(layered("/work", map[string]string{userFile: "[colors.dark]\nlive = \"#ffcc00\"\n"}))
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Colors["dark"]["live"]; got != "#ffcc00" {
		t.Errorf("live = %q", got)
	}
}
