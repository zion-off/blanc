package tui

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/domain"
)

func TestFilter_SlashFiltersOnlyTheFocusedCard(t *testing.T) {
	be := threeLists()
	be.seedItem(1, "milk run")
	h := newHarness(t, be, nil)
	h.keys("/")
	h.typeText("milk")
	h.keys("enter")
	h.requireText("milk run")
	if h.contains("w1") {
		t.Fatalf("filtered card still lists non-matching items:\n%s", h.screen())
	}
	h.requireText("h1")
	h.requireText("r1")
}

func TestFilter_NarrowsTheRowsAsYouTypeWithoutReading(t *testing.T) {
	be := threeLists()
	be.seedItem(1, "milk run")
	be.seedItem(1, "Ünïcode MILK")
	h := newHarness(t, be, nil)
	be.calls = nil
	h.keys("/")
	h.typeText("milk")
	cd := h.m.ws.focused()
	if got := rowTitlesOf(cd); !slices.Equal(got, []string{"milk run", "Ünïcode MILK"}) {
		t.Fatalf("rows = %v, want the items whose title holds the text, ignoring case", got)
	}
	h.keys("esc")
	if got := rowTitlesOf(cd); len(got) != 4 {
		t.Fatalf("rows after clearing = %v, want every item back", got)
	}
	if len(be.calls) != 0 {
		t.Fatalf("calls = %v; the search reads nothing", be.calls)
	}
}

func TestFilter_FoldsCaseTheWayTheStoreDoes(t *testing.T) {
	cases := []struct {
		query string
		want  []string
	}{
		{"über", []string{"Über Straße", "ÜBER plan"}},
		{"ς", []string{"σίγμα ΣΊΓΜΑ"}},
		{"ΊΓ", []string{"σίγμα ΣΊΓΜΑ"}},
		{"kelvin k", []string{"Kelvin \u212a"}},
		{"straSSe", nil},
	}
	for _, tc := range cases {
		t.Run(tc.query, func(t *testing.T) {
			be := newFakeBackend()
			be.seedList("Work", "Über Straße", "ÜBER plan", "σίγμα ΣΊΓΜΑ", "Kelvin \u212a")
			h := newHarness(t, be, nil)
			h.keys("/")
			h.typeText(tc.query)
			if got := rowTitlesOf(h.m.ws.focused()); !slices.Equal(got, tc.want) {
				t.Fatalf("rows = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestFilter_EscClearsAndRestoresItems(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("/")
	h.typeText("w2")
	h.keys("enter")
	if h.contains("w1") {
		t.Fatal("filter not applied")
	}
	h.keys("esc")
	h.requireText("w1")
	h.requireText("w2")
}

func TestFilter_SurvivesReloadsAndIsPerCard(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("/")
	h.typeText("w2")
	h.keys("enter")
	title := "w1 renamed"
	if _, err := (itemAdapter{be}).Update(context.Background(), []domain.Item{h.heldItem(1)}, domain.ItemPatch{Title: &title}); err != nil {
		t.Fatal(err)
	}
	h.deliver()
	if h.contains("w1") {
		t.Fatalf("filter lost on reload:\n%s", h.screen())
	}
	if h.m.ws.cards[2].filterActive() {
		t.Fatal("filter leaked into another card")
	}
}

func TestFilter_ClearButtonDropsIt(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("/")
	h.typeText("w2")
	h.keys("enter")
	h.clickRegion(hitFilterClear, forList(1))
	if h.m.ws.cards[1].filterActive() {
		t.Fatal("filter still active")
	}
}

func TestFilter_KeysAreTypedNotInterpreted(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("/")
	h.typeText("czq")
	if len(h.m.ws.shown) != 3 || h.m.ws.maxed != 0 {
		t.Fatal("shortcuts fired while typing a filter")
	}
}

func TestMoveToList_PickerSendsTheItemToTheChosenList(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("m")
	h.requireText("to")
	h.keys("j", "enter")
	if !slices.Contains(be.titles(3), "w1") || slices.Contains(be.titles(1), "w1") {
		t.Fatalf("work=%v reading=%v", be.titles(1), be.titles(3))
	}
	h.requireText("Moved")
}

func TestMoveToList_OnlyOneListExplains(t *testing.T) {
	be := newFakeBackend()
	be.seedList("Solo", "a")
	h := newHarness(t, be, nil)
	h.keys("m")
	h.requireText("no other list")
}

func TestMoveToList_EmptyCardExplains(t *testing.T) {
	be := newFakeBackend()
	be.seedList("Empty")
	be.seedList("Other", "x")
	h := newHarness(t, be, nil)
	h.keys("m")
	h.requireText("No item selected")
}

func TestNotes_EditorSavesWithCtrlS(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("N")
	h.typeText("first")
	h.keys("enter")
	h.typeText("second")
	h.keys("ctrl+s")
	if got := be.items[0].Notes; got != "first\nsecond" {
		t.Fatalf("notes = %q", got)
	}
	if h.m.ov.modals.open() {
		t.Fatal("editor still open")
	}
}

func TestNotes_EscWithChangesAsksBeforeDiscarding(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("N")
	h.typeText("draft")
	h.keys("esc")
	h.requireText("Discard")
	h.keys("esc")
	if be.items[0].Notes != "" {
		t.Fatalf("notes = %q", be.items[0].Notes)
	}
}

func TestNotes_EscWithoutChangesClosesAtOnce(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("N", "esc")
	if h.m.ov.modals.open() {
		t.Fatal("editor must close without a prompt")
	}
}

func TestHelp_QuestionMarkListsEffectiveKeys(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{width: 120, height: 60, overrides: map[string][]string{"maximize": {"M"}}})
	h.keys("?")
	for _, want := range []string{"Cards and lists", "Items", "maximize", "hide-card"[:4], "1-9"} {
		if !strings.Contains(strings.ToLower(h.screen()), strings.ToLower(want)) {
			t.Errorf("help misses %q:\n%s", want, h.screen())
		}
	}
	h.requireText("M")
}

func TestKeyOverrides_RebindAndDisable(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{overrides: map[string][]string{"maximize": {"M"}, "hide-card": {}}})
	h.keys("z")
	if h.m.ws.maxed != 0 {
		t.Fatal("z must be unbound after the override")
	}
	h.keys("M")
	if h.m.ws.maxed != 1 {
		t.Fatal("M must maximize")
	}
	h.keys("esc", "c")
	if !h.m.ws.isShown(1) {
		t.Fatal("disabled hide-card must do nothing")
	}
}

func TestToast_ErrorsFromTheBackendAreShown(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	be.failWith = domain.Invalid("disk on fire")
	h.keys("x")
	h.requireText("disk on fire")
}

func TestScreen_TooSmallMessage(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{width: 30, height: 8})
	h.requireText("Terminal too small")
}

func TestScreen_EmptyStoreInvitesANewList(t *testing.T) {
	h := newHarness(t, newFakeBackend(), nil)
	h.requireText("New list")
	h.keys("n")
	h.typeText("First")
	h.keys("enter")
	h.requireText("First")
}
