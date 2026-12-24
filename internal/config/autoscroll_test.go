package config_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/config"
	"github.com/zion-off/blanc/internal/domain"
)

func TestAutoScroll_DefaultsToOpeningPastClosedStatuses(t *testing.T) {
	cfg, err := config.Load(layered("/work", nil))
	if err != nil {
		t.Fatal(err)
	}
	if want := (config.AutoScroll{When: domain.AutoScrollOpen}); !reflect.DeepEqual(cfg.AutoScroll, want) {
		t.Errorf("auto_scroll = %+v, want %+v", cfg.AutoScroll, want)
	}
}

func TestAutoScroll_AProjectFileOverridesPerKey(t *testing.T) {
	files := map[string]string{
		userFile:                   "[auto_scroll]\nwhen = \"follow\"\nstatuses = [\"done\"]\n",
		"/repo/.blanc/config.toml": "[auto_scroll]\nstatuses = []\n",
	}
	cfg, err := config.Load(layered("/repo", files))
	if err != nil {
		t.Fatal(err)
	}
	if want := (config.AutoScroll{When: domain.AutoScrollFollow, Statuses: []string{}}); !reflect.DeepEqual(cfg.AutoScroll, want) {
		t.Errorf("auto_scroll = %+v, want %+v", cfg.AutoScroll, want)
	}
}

func TestAutoScroll_BadValuesNameTheFileAndTheKey(t *testing.T) {
	for key, value := range map[string]string{"when": `"always"`, "statuses": `["Not A Key"]`} {
		t.Run(key, func(t *testing.T) {
			_, err := config.Load(layered("/work", map[string]string{userFile: "[auto_scroll]\n" + key + " = " + value + "\n"}))
			if err == nil || !strings.Contains(err.Error(), userFile) || !strings.Contains(err.Error(), "auto_scroll."+key) {
				t.Fatalf("err = %v, want one naming %s and auto_scroll.%s", err, userFile, key)
			}
		})
	}
}
