package cli

import (
	"reflect"
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/config"
)

var sampleViews = map[string]config.View{
	"default": {All: true},
	"work":    {Lists: []string{"Work"}, Maximized: "Work"},
	"two":     {Lists: []string{"Work", "Home"}},
}

func TestResolveView(t *testing.T) {
	cases := []struct {
		name  string
		flags launchFlags
		views map[string]config.View
		want  ViewSpec
	}{
		{"no flags, no views: all lists", launchFlags{}, nil, ViewSpec{All: true}},
		{"no flags: the default view", launchFlags{}, sampleViews, ViewSpec{Name: "default", All: true}},
		{"named view", launchFlags{view: "work", viewSet: true}, sampleViews, ViewSpec{Name: "work", Lists: []string{"Work"}, Maximized: "Work"}},
		{"explicit lists have no name", launchFlags{lists: []string{"Work", "3"}, listsSet: true}, sampleViews, ViewSpec{Lists: []string{"Work", "3"}}},
		{"explicit lists are cleaned", launchFlags{lists: []string{" Work ", "Work", "Home"}, listsSet: true}, nil, ViewSpec{Lists: []string{"Work", "Home"}}},
		{"max on top of the default", launchFlags{max: "Home", maxSet: true}, sampleViews, ViewSpec{Name: "default", All: true, Maximized: "Home"}},
		{"max replaces the view's own", launchFlags{view: "work", viewSet: true, max: "Home", maxSet: true}, sampleViews, ViewSpec{Name: "work", Lists: []string{"Work"}, Maximized: "Home"}},
		{"max on explicit lists", launchFlags{lists: []string{"Work", "Home"}, listsSet: true, max: "Work", maxSet: true}, nil, ViewSpec{Lists: []string{"Work", "Home"}, Maximized: "Work"}},
		{"max on all lists", launchFlags{max: "Work", maxSet: true}, nil, ViewSpec{All: true, Maximized: "Work"}},
	}
	for _, tc := range cases {
		got, err := resolveView(tc.flags, tc.views)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func TestResolveViewDoesNotShareTheConfigSlice(t *testing.T) {
	views := map[string]config.View{"work": {Lists: []string{"Work"}}}
	spec, err := resolveView(launchFlags{view: "work", viewSet: true}, views)
	if err != nil {
		t.Fatal(err)
	}
	spec.Lists[0] = "changed"
	if views["work"].Lists[0] != "Work" {
		t.Error("resolveView returned the config's own slice")
	}
}

func TestResolveViewErrors(t *testing.T) {
	cases := []struct {
		name    string
		flags   launchFlags
		views   map[string]config.View
		message string
	}{
		{"unknown view lists the known ones", launchFlags{view: "nope", viewSet: true}, sampleViews, "unknown view 'nope'; known views: default, two, work"},
		{"unknown view without any views", launchFlags{view: "nope", viewSet: true}, nil, "no views are defined"},
		{"lists and view together", launchFlags{lists: []string{"a"}, listsSet: true, view: "work", viewSet: true}, sampleViews, "either --lists or --view"},
		{"empty list name", launchFlags{lists: []string{"a", " "}, listsSet: true}, nil, "empty name"},
		{"empty max", launchFlags{max: " ", maxSet: true}, nil, "--max needs"},
	}
	for _, tc := range cases {
		_, err := resolveView(tc.flags, tc.views)
		var usage *usageError
		if err == nil || !asUsage(err, &usage) || !strings.Contains(err.Error(), tc.message) {
			t.Errorf("%s: err = %v, want a usage error containing %q", tc.name, err, tc.message)
		}
	}
}

func asUsage(err error, target **usageError) bool {
	u, ok := err.(*usageError)
	*target = u
	return ok
}
