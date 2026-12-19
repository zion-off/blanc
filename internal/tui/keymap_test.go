package tui

import (
	"bytes"
	"log/slog"
	"slices"
	"strings"
	"testing"
)

func feedAll(r *resolver, keys ...string) resolution {
	var last resolution
	for _, k := range keys {
		last = r.feed(k)
	}
	return last
}

func TestResolver_SingleKeysAndSequences(t *testing.T) {
	km := newKeymap(nil, discardLog())
	cases := []struct {
		name string
		keys []string
		want actionKind
	}{
		{"j selects the next item", []string{"j"}, actDown},
		{"arrow down", []string{"down"}, actDown},
		{"gg goes to the first item", []string{"g", "g"}, actTop},
		{"dd deletes the item", []string{"d", "d"}, actDelete},
		{"D deletes the item", []string{"D"}, actDelete},
		{"enter edits the title", []string{"enter"}, actEditTitle},
		{"space toggles", []string{"space"}, actToggle},
		{"q quits", []string{"q"}, actQuit},
		{"l focuses the next card", []string{"l"}, actFocusNext},
		{"h focuses the previous card", []string{"h"}, actFocusPrev},
		{"tab focuses the next card", []string{"tab"}, actFocusNext},
		{"z maximizes", []string{"z"}, actMaximize},
		{"c hides the card", []string{"c"}, actHideCard},
		{"H moves the card left", []string{"H"}, actMoveCardLeft},
		{"L moves the card right", []string{"L"}, actMoveCardRight},
		{"v chooses lists", []string{"v"}, actChooseLists},
		{"n creates a list", []string{"n"}, actNewList},
		{"X deletes the list", []string{"X"}, actDeleteList},
		{"s opens the status popover", []string{"s"}, actStatus},
		{"p opens the actions of the item", []string{"p"}, actItemActions},
		{"P opens the actions of the list", []string{"P"}, actListActions},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := feedAll(newResolver(km.bindings), tc.keys...)
			if !res.matched || res.act.Kind != tc.want {
				t.Fatalf("got %+v, want action %s", res, kindName(tc.want))
			}
		})
	}
}

func TestResolver_Counts(t *testing.T) {
	r := newResolver(newKeymap(nil, discardLog()).bindings)
	res := feedAll(r, "1", "2", "j")
	if !res.matched || res.act.Kind != actDown || res.act.Count != 12 {
		t.Fatalf("12j = %+v", res)
	}
	if got := r.pendingText(); got != "" {
		t.Errorf("pending after resolve = %q", got)
	}
	res = feedAll(r, "3", "G")
	if res.act.Kind != actBottom || res.act.Count != 3 {
		t.Errorf("3G = %+v", res)
	}
	res = feedAll(r, "1", "0", "k")
	if res.act.Count != 10 {
		t.Errorf("10k count = %d, want 10", res.act.Count)
	}
}

func TestResolver_PendingIndicatorAndCancel(t *testing.T) {
	r := newResolver(newKeymap(nil, discardLog()).bindings)
	r.feed("3")
	r.feed("d")
	if got := r.pendingText(); got != "3d" {
		t.Fatalf("pending = %q, want 3d", got)
	}
	if res := r.feed("esc"); res.matched || !res.consumed {
		t.Errorf("esc should cancel the pending sequence and be consumed, got %+v", res)
	}
	if r.pendingText() != "" {
		t.Error("pending not cleared by esc")
	}
	r.feed("d")
	if res := r.feed("x"); res.matched {
		t.Error("an unknown continuation must not match")
	}
	if r.pendingText() != "" {
		t.Error("pending not cleared after an unknown continuation")
	}
}

func TestResolver_ZeroIsNotACountStart(t *testing.T) {
	r := newResolver(newKeymap(nil, discardLog()).bindings)
	if res := r.feed("0"); res.consumed {
		t.Error("0 with no count must not be consumed")
	}
}

func TestDefaultBindingsHaveNoConflicts(t *testing.T) {
	km := newKeymap(nil, discardLog())
	for i, a := range km.bindings {
		for j, b := range km.bindings {
			if i >= j {
				continue
			}
			if firstConflict(a.keys, [][]string{b.keys}) != nil {
				t.Errorf("default bindings %s (%v) and %s (%v) conflict", kindName(a.kind), a.keys, kindName(b.kind), b.keys)
			}
		}
	}
}

func TestEveryKeyboardActionHasAStableName(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range actionSpecs {
		if s.name == "" || strings.ToLower(s.name) != s.name || strings.ContainsAny(s.name, " _") {
			t.Errorf("action name %q is not kebab-case", s.name)
		}
		if seen[s.name] {
			t.Errorf("duplicate action name %q", s.name)
		}
		seen[s.name] = true
	}
}

func logCapture() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	return slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn})), &buf
}

func keysOf(km *keymap, name string) []string {
	return km.displays(km.actions[km.indexOf(name)])
}

func TestOverride_ReplacesOnlyThatActionsKeys(t *testing.T) {
	km := newKeymap(map[string][]string{nameToggleDone: {"t"}}, discardLog())
	if got := keysOf(km, nameToggleDone); !slices.Equal(got, []string{"t"}) {
		t.Errorf("toggle-done keys = %v, want [t]", got)
	}
	if got := keysOf(km, nameMoveDown); !slices.Equal(got, []string{"j", "down"}) {
		t.Errorf("move-down must keep its defaults, got %v", got)
	}
	r := newResolver(km.bindings)
	if res := r.feed("t"); !res.matched || res.act.Kind != actToggle {
		t.Errorf("t should toggle, got %+v", res)
	}
	if res := r.feed("x"); res.matched {
		t.Error("the default x must no longer toggle")
	}
}

func TestOverride_AcceptsSequencesAndNamedKeys(t *testing.T) {
	km := newKeymap(map[string][]string{
		nameDelete:   {"xx", "ctrl+x"},
		nameQuit:     {"Q", "ctrl+q"},
		nameGoBottom: {"G", "shift+tab"},
	}, discardLog())
	if got := keysOf(km, nameDelete); !slices.Equal(got, []string{"xx", "ctrl+x"}) {
		t.Errorf("delete keys = %v", got)
	}
	r := newResolver(km.bindings)
	if res := feedAll(r, "x", "x"); !res.matched || res.act.Kind != actDelete {
		t.Errorf("xx should delete, got %+v", res)
	}
	if res := r.feed("ctrl+q"); !res.matched || res.act.Kind != actQuit {
		t.Errorf("ctrl+q should quit, got %+v", res)
	}
}

func TestOverride_CollisionOverrideWinsAndDisplacedLosesKey(t *testing.T) {
	log, out := logCapture()
	km := newKeymap(map[string][]string{nameToggleDone: {"enter"}}, log)

	if got := keysOf(km, nameToggleDone); !slices.Equal(got, []string{"enter"}) {
		t.Errorf("toggle-done keys = %v, want [enter]", got)
	}
	if got := keysOf(km, nameEditTitle); slices.Contains(got, "enter") || !slices.Contains(got, "e") {
		t.Errorf("edit-title must lose only enter, got %v", got)
	}
	if res := newResolver(km.bindings).feed("enter"); res.act.Kind != actToggle {
		t.Errorf("enter in items should now toggle, got %s", kindName(res.act.Kind))
	}
	if !strings.Contains(out.String(), "displaced") {
		t.Errorf("collision must be logged as a warning, got %q", out.String())
	}
}

func TestOverride_PrefixCollisionCounts(t *testing.T) {
	km := newKeymap(map[string][]string{nameFilter: {"g"}}, discardLog())
	if got := keysOf(km, nameGoTop); slices.Contains(got, "gg") {
		t.Errorf("gg is a sequence starting with the new single key g and must be displaced, got %v", got)
	}
}

func TestOverride_UnknownActionAndBadKeysAreIgnored(t *testing.T) {
	log, out := logCapture()
	km := newKeymap(map[string][]string{
		"does-not-exist": {"z"},
		nameMoveDown:     {"", "ctrl+", "7"},
		nameQuit:         {"Q", "ctrl+bogus"},
	}, log)
	if got := keysOf(km, nameMoveDown); !slices.Equal(got, []string{"j", "down"}) {
		t.Errorf("an override with no usable keys must keep the defaults, got %v", got)
	}
	if got := keysOf(km, nameQuit); !slices.Equal(got, []string{"Q"}) {
		t.Errorf("valid keys of a partly invalid override are kept, got %v", got)
	}
	for _, want := range []string{"unknown action", "unparsable", "no usable keys"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("log lacks %q warning:\n%s", want, out.String())
		}
	}
}

func TestOverride_EmptyListUnbindsAction(t *testing.T) {
	km := newKeymap(map[string][]string{nameHelp: {}}, discardLog())
	if got := keysOf(km, nameHelp); len(got) != 0 {
		t.Errorf("help should be unbound, got %v", got)
	}
}

func TestOverride_TwoOverridesCollidingIsDeterministic(t *testing.T) {
	first := newKeymap(map[string][]string{nameAddEnd: {"z"}, nameFilter: {"z"}}, discardLog())
	second := newKeymap(map[string][]string{nameFilter: {"z"}, nameAddEnd: {"z"}}, discardLog())
	for _, km := range []*keymap{first, second} {
		if got := keysOf(km, nameFilter); !slices.Equal(got, []string{"z"}) {
			t.Errorf("filter (later by name) should win z, got %v", got)
		}
		if got := keysOf(km, nameAddEnd); len(got) != 0 {
			t.Errorf("add-end should lose z, got %v", got)
		}
	}
}

func TestParseSequence(t *testing.T) {
	cases := map[string][]string{
		"x":         {"x"},
		"J":         {"J"},
		"space":     {"space"},
		"gg":        {"g", "g"},
		"g g":       {"g", "g"},
		"ctrl+d":    {"ctrl+d"},
		"Ctrl+D":    {"ctrl+d"},
		"shift+tab": {"shift+tab"},
		"enter":     {"enter"},
		"escape":    {"esc"},
		"pgdown":    {"pgdown"},
		"?":         {"?"},
		"/":         {"/"},
		"ctrl+up":   {"ctrl+up"},
	}
	for in, want := range cases {
		got, err := parseSequence(in)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("parseSequence(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "   ", "ctrl+", "ctrl+ctrl+x", "1", "j1", "alt+"} {
		if got, err := parseSequence(bad); err == nil {
			t.Errorf("parseSequence(%q) = %v, want error", bad, got)
		}
	}
}

func TestBindings_ReportsEffectiveKeys(t *testing.T) {
	defaults := Bindings(nil)
	if len(defaults) != len(actionSpecs) {
		t.Fatalf("got %d bindings, want %d", len(defaults), len(actionSpecs))
	}
	for _, b := range defaults {
		if b.Overridden || b.Action == "" || b.Description == "" {
			t.Errorf("unexpected default entry %+v", b)
		}
	}

	custom := Bindings(map[string][]string{nameToggleDone: {"t", "space"}, nameEditTitle: {"enter"}})
	byName := map[string]BindingInfo{}
	for _, b := range custom {
		byName[b.Action] = b
	}
	if b := byName[nameToggleDone]; !slices.Equal(b.Keys, []string{"t", "space"}) || !b.Overridden {
		t.Errorf("toggle-done = %+v", b)
	}
	if b := byName[nameMoveDown]; b.Overridden {
		t.Errorf("move-down must not be flagged: %+v", b)
	}
	if b := byName[nameDelete]; !slices.Equal(b.Keys, []string{"dd", "D"}) {
		t.Errorf("delete = %+v", b)
	}
}

func TestBindings_OrderIsStableAndMatchesSpecs(t *testing.T) {
	got := Bindings(nil)
	for i, s := range actionSpecs {
		if got[i].Action != s.name {
			t.Fatalf("entry %d = %s, want %s", i, got[i].Action, s.name)
		}
	}
}

func TestBindings_CardViewActionsAreRegisteredWithTheirDefaultKeys(t *testing.T) {
	want := map[string][]string{
		"maximize":        {"z"},
		"hide-card":       {"c"},
		"undo-hide":       {"u"},
		"choose-lists":    {"v"},
		"move-card-left":  {"H"},
		"move-card-right": {"L"},
		"new-list":        {"n"},
		"rename-list":     {"r"},
		"delete-list":     {"X"},
		"archive-list":    {"Z"},
		"show-archived":   {"V"},
		"assign-list":     {"@"},
		"status-picker":   {"s"},
		"filter":          {"/"},
		"move-to-list":    {"m"},
		"assign":          {"A"},
		"edit-meta":       {"M"},
		"actions":         {"p"},
		"list-actions":    {"P"},
	}
	got := map[string][]string{}
	for _, b := range Bindings(nil) {
		got[b.Action] = b.Keys
	}
	for name, keys := range want {
		have, ok := got[name]
		if !ok {
			t.Errorf("action %q is not registered", name)
			continue
		}
		for _, k := range keys {
			if !slices.Contains(have, k) {
				t.Errorf("%s: keys %v lack %q", name, have, k)
			}
		}
	}
}

func TestBindings_RemovedSidebarActionsAreGone(t *testing.T) {
	for _, b := range Bindings(nil) {
		if b.Action == "open-list" || b.Action == "back-to-lists" {
			t.Errorf("sidebar-era action %q is still registered", b.Action)
		}
	}
}

func TestBindings_NextAndPreviousCardKeepTheirStableNames(t *testing.T) {
	got := map[string][]string{}
	for _, b := range Bindings(nil) {
		got[b.Action] = b.Keys
	}
	for _, k := range []string{"tab", "l", "right"} {
		if !slices.Contains(got["next-pane"], k) {
			t.Errorf("next-pane lacks %q: %v", k, got["next-pane"])
		}
	}
	for _, k := range []string{"shift+tab", "h", "left"} {
		if !slices.Contains(got["prev-pane"], k) {
			t.Errorf("prev-pane lacks %q: %v", k, got["prev-pane"])
		}
	}
}
