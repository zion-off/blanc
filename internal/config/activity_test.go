package config_test

import (
	"strings"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/config"
)

func TestActivity_DefaultsToShowingAListThatChangedInTheLastTenMinutesAndBlinking(t *testing.T) {
	cfg, err := config.Load(layered("/work", nil))
	if err != nil {
		t.Fatal(err)
	}
	want := config.Activity{Show: true, LiveWithin: 10 * time.Minute, Blink: true}
	if cfg.Activity != want {
		t.Errorf("activity = %+v, want %+v", cfg.Activity, want)
	}
}

func TestActivity_CanBeSetInTheUserFileAndOverriddenPerKeyByAProjectFile(t *testing.T) {
	files := map[string]string{
		userFile:                   "[activity]\nlive_within = \"2m\"\nblink = false\n",
		"/repo/.blanc/config.toml": "[activity]\nshow = false\nlive_within = \"30s\"\n",
	}
	cfg, err := config.Load(layered("/repo", files))
	if err != nil {
		t.Fatal(err)
	}
	want := config.Activity{Show: false, LiveWithin: 30 * time.Second, Blink: false}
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

func TestColors_AcceptsTheLiveToken(t *testing.T) {
	cfg, err := config.Load(layered("/work", map[string]string{userFile: "[colors.dark]\nlive = \"#ffcc00\"\n"}))
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Colors["dark"]["live"]; got != "#ffcc00" {
		t.Errorf("live = %q", got)
	}
}
