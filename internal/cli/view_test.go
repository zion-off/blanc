package cli_test

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/cli"
)

const viewsConfig = `
corners = "square"

[colors.dark]
accent = "#336699"
bg = "#101010"

[colors.light]
card = "#fafafa"

[view.default]
lists = "all"

[view.work]
lists = ["Work"]
maximized = "Work"

[view.both]
lists = ["Work", "Home"]
`

func launch(t *testing.T, h *harness, args ...string) cli.ViewSpec {
	t.Helper()
	h.terminal().must(args...)
	if h.tui.launched != 1 {
		t.Fatalf("TUI launched %d times for %v", h.tui.launched, args)
	}
	return h.tui.view
}

func TestBareBlancOpensAllListsWithoutViews(t *testing.T) {
	if got := launch(t, newHarness(t)); !reflect.DeepEqual(got, cli.ViewSpec{All: true}) {
		t.Errorf("view = %+v", got)
	}
}

func TestBareBlancOpensTheDefaultView(t *testing.T) {
	h := newHarness(t)
	h.userConfig(viewsConfig)
	if got := launch(t, h); got.Name != "default" || !got.All {
		t.Errorf("view = %+v", got)
	}
}

func TestViewFlagPicksANamedView(t *testing.T) {
	h := newHarness(t)
	h.userConfig(viewsConfig)
	got := launch(t, h, "--view", "work")
	if got.Name != "work" || got.All || !reflect.DeepEqual(got.Lists, []string{"Work"}) || got.Maximized != "Work" {
		t.Errorf("view = %+v", got)
	}
}

func TestListsFlagMakesAnExplicitView(t *testing.T) {
	for _, args := range [][]string{{"--lists", "Work,3"}, {"-l", "Work,3"}, {"-l", "Work", "-l", "3"}, {"--lists=Work,3"}} {
		h := newHarness(t)
		h.userConfig(viewsConfig)
		got := launch(t, h, args...)
		if got.Name != "" || got.All || !reflect.DeepEqual(got.Lists, []string{"Work", "3"}) {
			t.Errorf("%v: view = %+v", args, got)
		}
	}
}

func TestMaxFlagAppliesOnTopOfTheChosenView(t *testing.T) {
	h := newHarness(t)
	h.userConfig(viewsConfig)
	got := launch(t, h, "--view", "both", "--max", "Home")
	if got.Name != "both" || got.Maximized != "Home" || len(got.Lists) != 2 {
		t.Errorf("view = %+v", got)
	}
	h = newHarness(t)
	h.userConfig(viewsConfig)
	if got := launch(t, h, "--max", "Work"); got.Name != "default" || !got.All || got.Maximized != "Work" {
		t.Errorf("max on default = %+v", got)
	}
}

func TestLaunchFlagsCombineWithGlobalFlags(t *testing.T) {
	h := newHarness(t)
	if got := launch(t, h, "-v", "--lists", "Work", "--backend", "sqlite"); !reflect.DeepEqual(got.Lists, []string{"Work"}) {
		t.Errorf("view = %+v", got)
	}
}

func TestUnknownViewIsAUsageErrorAndDoesNotOpenTheStore(t *testing.T) {
	h := newHarness(t).terminal()
	h.userConfig(viewsConfig)
	h.expectExit(cli.ExitUsage, "--view", "nope")
	if !strings.Contains(h.Err.String(), "unknown view 'nope'; known views: both, default, work") {
		t.Errorf("stderr = %q", h.Err)
	}
	if h.tui.launched != 0 {
		t.Error("TUI launched for an unknown view")
	}
	if _, err := os.Stat(h.dbPath); !os.IsNotExist(err) {
		t.Errorf("the store was opened before the view was validated: %v", err)
	}
}

func TestListsWithViewIsAUsageError(t *testing.T) {
	h := newHarness(t).terminal()
	h.userConfig(viewsConfig)
	h.expectExit(cli.ExitUsage, "--lists", "Work", "--view", "work")
	if !strings.Contains(h.Err.String(), "either --lists or --view") {
		t.Errorf("stderr = %q", h.Err)
	}
}

func TestLaunchFlagsWithACommandAreUsageErrors(t *testing.T) {
	cases := [][]string{
		{"--lists", "Work", "list", "ls"},
		{"-l", "Work", "item", "ls", "Work"},
		{"--max", "Work", "watch"},
		{"--view", "work", "config", "show"},
		{"--lists", "Work", "help"},
		{"list", "ls", "--lists", "Work"},
		{"item", "ls", "Work", "--view", "work"},
		{"watch", "--max", "Work"},
	}
	for _, args := range cases {
		h := newHarness(t)
		h.expectExit(cli.ExitUsage, args...)
		if !strings.Contains(h.Err.String(), "applies only to the interactive view") {
			t.Errorf("blanc %v: stderr = %q", args, h.Err)
		}
		if h.Out.String() != "" {
			t.Errorf("blanc %v: stdout = %q", args, h.Out)
		}
	}
}

func TestLaunchFlagsWithoutATerminalPrintUsage(t *testing.T) {
	h := newHarness(t)
	h.expectExit(cli.ExitUsage, "--lists", "Work")
	if !strings.Contains(h.Err.String(), "Usage:") || h.tui.launched != 0 {
		t.Errorf("stderr = %q, launched = %d", h.Err, h.tui.launched)
	}
}

func TestHelpMentionsLaunchFlags(t *testing.T) {
	h := newHarness(t)
	out := h.must("--help")
	for _, want := range []string{"--lists", "--max", "--view", "BLANC_CORNERS", "view.default"} {
		if !strings.Contains(out, want) {
			t.Errorf("help lacks %q", want)
		}
	}
}

func TestConfigShowIncludesCornersColorsAndViews(t *testing.T) {
	h := newHarness(t)
	h.userConfig(viewsConfig)
	out := h.must("config", "show")
	for _, want := range []string{
		"corners\tsquare\n",
		"colors_dark.bg\t#101010\n",
		"colors_dark.accent\t#336699\n",
		"colors_light.card\t#fafafa\n",
		"view_default\tall\n",
		"view_work\tWork; maximized Work\n",
		"view_both\tWork, Home\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("config show lacks %q:\n%s", want, out)
		}
	}
	if strings.Index(out, "colors_dark.bg") > strings.Index(out, "colors_dark.accent") {
		t.Errorf("colors are not in palette order:\n%s", out)
	}
	if _, err := os.Stat(h.dbPath); !os.IsNotExist(err) {
		t.Errorf("config show opened the store: %v", err)
	}
}

func TestConfigShowJSONHasStructuredViewsAndColors(t *testing.T) {
	h := newHarness(t)
	h.userConfig(viewsConfig)
	var got struct {
		Corners string                       `json:"corners"`
		Colors  map[string]map[string]string `json:"colors"`
		Views   map[string]struct {
			All       bool     `json:"all"`
			Lists     []string `json:"lists"`
			Maximized string   `json:"maximized"`
		} `json:"views"`
	}
	if err := json.Unmarshal([]byte(h.must("config", "show", "--json")), &got); err != nil {
		t.Fatal(err)
	}
	if got.Corners != "square" || got.Colors["dark"]["accent"] != "#336699" || got.Colors["light"]["card"] != "#fafafa" {
		t.Errorf("corners/colors = %+v", got)
	}
	if v := got.Views["default"]; !v.All || v.Lists == nil || len(v.Lists) != 0 {
		t.Errorf("default view = %+v (lists must be an empty array)", v)
	}
	if v := got.Views["work"]; v.All || !reflect.DeepEqual(v.Lists, []string{"Work"}) || v.Maximized != "Work" {
		t.Errorf("work view = %+v", v)
	}
}

func TestConfigShowWithoutViewsOrColorsUsesEmptyCollections(t *testing.T) {
	h := newHarness(t)
	var got map[string]any
	if err := json.Unmarshal([]byte(h.must("config", "show", "--json")), &got); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"colors", "views"} {
		if v, ok := got[key].(map[string]any); !ok || len(v) != 0 {
			t.Errorf("%s = %v, want {}", key, got[key])
		}
	}
	if got["corners"] != "square" {
		t.Errorf("default corners = %v", got["corners"])
	}
}

func TestInvalidCornersAndColorsAreErrorsThatNameTheFile(t *testing.T) {
	cases := map[string]string{
		`corners = "pointy"`:                  "corners",
		"[colors.dark]\nnope = \"#fff\"":      "nope",
		"[colors.dark]\nbg = \"red\"":         "bg",
		"[view.x]\nlists = 5":                 "view.x",
		"[colors.midnight]\nbg = \"#000000\"": "midnight",
	}
	for content, want := range cases {
		h := newHarness(t)
		path := h.userConfig(content)
		h.expectExit(cli.ExitUsage, "config", "show")
		if !strings.Contains(h.Err.String(), want) {
			t.Errorf("%q: stderr = %q, want it to mention %q", content, h.Err, want)
		}
		_ = path
	}
}

func TestConfigShowReportsTheActivityDisplay(t *testing.T) {
	h := newHarness(t)
	if out := h.must("config", "show"); !strings.Contains(out, "activity\tshown; live within 30m0s, fading; cards hide after 1 day without changes\n") {
		t.Errorf("config show without a config lacks the default activity:\n%s", out)
	}
	h.userConfig("[activity]\nlive_within = \"2m\"\nfade = false\nauto_hide_after_days = 3\n")
	var got struct {
		Activity struct {
			Show              bool   `json:"show"`
			LiveWithin        string `json:"live_within"`
			Fade              bool   `json:"fade"`
			AutoHideAfterDays int    `json:"auto_hide_after_days"`
		} `json:"activity"`
	}
	if err := json.Unmarshal([]byte(h.must("config", "show", "--json")), &got); err != nil {
		t.Fatal(err)
	}
	if !got.Activity.Show || got.Activity.LiveWithin != "2m0s" || got.Activity.Fade || got.Activity.AutoHideAfterDays != 3 {
		t.Errorf("activity = %+v, want shown, 2m0s, no fade and auto-hide after 3 days", got.Activity)
	}
	if out := h.must("config", "show"); !strings.Contains(out, "activity\tshown; live within 2m0s; cards hide after 3 days without changes\n") {
		t.Errorf("config show lacks the configured activity:\n%s", out)
	}
}

func TestConfigShowReportsAutoHideOff(t *testing.T) {
	h := newHarness(t)
	h.userConfig("[activity]\nshow = false\nauto_hide_after_days = 0\n")
	if out := h.must("config", "show"); !strings.Contains(out, "activity\thidden; auto-hide off\n") {
		t.Errorf("config show lacks the auto-hide that is off:\n%s", out)
	}
}
