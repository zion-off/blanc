package tui

import (
	tea "charm.land/bubbletea/v2"
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/domain"
)

func withMeta(t *testing.T, meta domain.Meta) *harness {
	t.Helper()
	be := threeLists()
	be.items[0].Meta = meta
	h := newHarness(t, be, nil)
	h.keys("z")
	return h
}

func metaOf(h *harness) domain.Meta { return h.be.items[0].Meta }

func metaRegion(h *harness, kind hitKind, index int) {
	h.t.Helper()
	h.clickRegion(kind, func(t hitTarget) bool { return t.index == index })
}

func TestInspectorMeta_HasItsOwnSectionWithRemoveButtonsAndAnAddLine(t *testing.T) {
	h := withMeta(t, domain.Meta{"ticket": "ENG-1", "branch": "main"})
	for _, want := range []string{"META", "branch", "main", "ticket", "ENG-1", "+ add"} {
		h.requireText(want)
	}
	if h.contains("BRANCH") || h.contains("TICKET") {
		t.Fatalf("keys must not be upper-cased:\n%s", h.screen())
	}
	if !strings.Contains(h.line(h.rowOf("branch")), " ×") {
		t.Fatalf("a key line needs a remove button: %q", h.line(h.rowOf("branch")))
	}
	if h.rowOf("META") < h.rowOf("No notes.") {
		t.Fatalf("the metadata section belongs below the notes:\n%s", h.screen())
	}
}

func TestInspectorMeta_ClickingAValueEditsItAndEnterSaves(t *testing.T) {
	h := withMeta(t, domain.Meta{"branch": "main", "ticket": "ENG-1"})
	metaRegion(h, hitInspectorMeta, 1)
	if !h.editorOpen() || h.m.ov.modals.open() {
		t.Fatal("a value must open an inline editor")
	}
	h.typeText("0")
	h.keys("enter")
	if got := metaOf(h); got["ticket"] != "ENG-10" || got["branch"] != "main" {
		t.Fatalf("meta = %v", got)
	}
	h.requireText("ENG-10")
}

func TestInspectorMeta_EscapeCancelsAndUnchangedValuesAreNotWritten(t *testing.T) {
	h := withMeta(t, domain.Meta{"branch": "main"})
	metaRegion(h, hitInspectorMeta, 0)
	h.typeText("x")
	h.keys("esc")
	if h.editorOpen() || h.writes() != 0 {
		t.Fatalf("open=%v writes=%d", h.editorOpen(), h.writes())
	}
	metaRegion(h, hitInspectorMeta, 0)
	row := h.regionOf(hitRow, forItem(2))
	h.click(row.x+3, row.y)
	if h.editorOpen() || h.writes() != 0 {
		t.Fatalf("an unchanged value must not be written: open=%v writes=%d", h.editorOpen(), h.writes())
	}
}

func TestInspectorMeta_AnEmptyValueIsValidAndKept(t *testing.T) {
	h := withMeta(t, domain.Meta{"branch": "main"})
	metaRegion(h, hitInspectorMeta, 0)
	for range 4 {
		h.keys("backspace")
	}
	h.keys("enter")
	if v, ok := metaOf(h)["branch"]; !ok || v != "" {
		t.Fatalf("meta = %v, want branch kept with an empty value", metaOf(h))
	}
	h.requireText("(empty)")
	metaRegion(h, hitInspectorMeta, 0)
	if !h.editorOpen() {
		t.Fatal("an empty value must stay clickable")
	}
}

func TestInspectorMeta_AddingAKeyTakesTheKeyThenTheValue(t *testing.T) {
	h := withMeta(t, nil)
	h.clickField(hitInspectorMetaAdd)
	if !h.editorOpen() {
		t.Fatal("+ add must open the editor")
	}
	h.typeText("ticket")
	h.keys("enter")
	h.requireText("ticket")
	if h.writes() != 0 {
		t.Fatal("the key alone must not be written")
	}
	h.typeText("ENG-7")
	h.keys("enter")
	if got := metaOf(h); got["ticket"] != "ENG-7" || len(got) != 1 {
		t.Fatalf("meta = %v", got)
	}
	if h.editorOpen() {
		t.Fatal("the saved row must close the editor")
	}
}

func TestInspectorMeta_MKeyStartsAddingAndEscapeDropsTheRowAtEitherStep(t *testing.T) {
	h := withMeta(t, nil)
	h.keys("M")
	if !h.editorOpen() {
		t.Fatal("M must start adding a key")
	}
	h.keys("esc")
	h.keys("M")
	h.typeText("ticket")
	h.keys("enter", "esc")
	if h.editorOpen() || h.writes() != 0 || len(metaOf(h)) != 0 {
		t.Fatalf("open=%v writes=%d meta=%v", h.editorOpen(), h.writes(), metaOf(h))
	}
	h.requireText("+ add")
}

func TestInspectorMeta_TypingAnExistingKeyJumpsToItsValue(t *testing.T) {
	h := withMeta(t, domain.Meta{"branch": "main"})
	h.keys("M")
	h.typeText("branch")
	h.keys("enter")
	h.typeText("-2")
	h.keys("enter")
	if got := metaOf(h); got["branch"] != "main-2" || len(got) != 1 {
		t.Fatalf("meta = %v", got)
	}
}

func TestInspectorMeta_AnInvalidKeyShowsTheDomainMessageAndStaysAtTheKeyStep(t *testing.T) {
	h := withMeta(t, nil)
	h.keys("M")
	h.typeText("Bad Key")
	h.keys("enter")
	h.requireText("lowercase letters")
	if !h.editorOpen() || h.writes() != 0 {
		t.Fatalf("open=%v writes=%d", h.editorOpen(), h.writes())
	}
}

func TestInspectorMeta_AValueRejectedByTheDomainKeepsTheEditorOpen(t *testing.T) {
	h := withMeta(t, domain.Meta{"branch": "main"})
	metaRegion(h, hitInspectorMeta, 0)
	h.send(pasteOf(strings.Repeat("v", domain.MaxMetaValueLen+1)))
	h.keys("enter")
	h.requireText("most 1024 characters")
	if !h.editorOpen() || metaOf(h)["branch"] != "main" {
		t.Fatalf("open=%v meta=%v", h.editorOpen(), metaOf(h))
	}
}

func TestInspectorMeta_TheRemoveButtonRemovesOnlyThatKey(t *testing.T) {
	h := withMeta(t, domain.Meta{"branch": "main", "ticket": "ENG-1"})
	metaRegion(h, hitInspectorMetaRemove, 0)
	got := metaOf(h)
	if _, has := got["branch"]; has || got["ticket"] != "ENG-1" {
		t.Fatalf("meta = %v", got)
	}
	if h.contains("branch") {
		t.Fatalf("the removed key is still shown:\n%s", h.screen())
	}
}

func TestInspectorMeta_CtrlDRemovesTheKeyWhileEditingItsValue(t *testing.T) {
	h := withMeta(t, domain.Meta{"branch": "main", "ticket": "ENG-1"})
	metaRegion(h, hitInspectorMeta, 1)
	h.keys("ctrl+d")
	got := metaOf(h)
	if _, has := got["ticket"]; has || got["branch"] != "main" || h.editorOpen() {
		t.Fatalf("meta = %v open=%v", got, h.editorOpen())
	}
}

func TestInspectorMeta_AnEditMergesWithAKeyAddedMeanwhile(t *testing.T) {
	h := withMeta(t, domain.Meta{"a": "1"})
	metaRegion(h, hitInspectorMeta, 0)
	h.be.items[0].Meta = domain.Meta{"a": "1", "b": "2"}
	h.typeText("0")
	h.keys("enter")
	if got := metaOf(h); got["a"] != "10" || got["b"] != "2" {
		t.Fatalf("meta = %v, an edit of a must keep the concurrent b", got)
	}
}

func TestInspectorMeta_MWithoutAnInspectorSaysWhereMetadataIsEdited(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("M")
	if h.editorOpen() || h.m.ov.modals.open() {
		t.Fatal("M must not open anything on the card grid")
	}
	if text, isErr := h.m.toast.current(); !strings.Contains(text, "open the inspector") || isErr {
		t.Fatalf("toast = %q (error %v)", text, isErr)
	}
}

func TestInspectorMeta_FooterListsTheMetaKey(t *testing.T) {
	h := maximized(t)
	h.requireText("M meta")
}

func TestInspectorMeta_NoLineIsWiderThanANarrowTerminalWhileEditing(t *testing.T) {
	width := inspectorMin + 2*gridMarginX
	h := newHarnessWith(t, threeLists(), harnessOpts{width: width, height: 24})
	h.be.items[0].Meta = domain.Meta{"claude.session.identifier.with.a.very.long.name": strings.Repeat("v", 80)}
	h.keys("ctrl+r", "z")
	metaRegion(h, hitInspectorMeta, 0)
	h.typeText(strings.Repeat("more ", 20))
	h.requireFits()
	h.keys("esc", "M")
	h.typeText(strings.Repeat("k", 70))
	h.requireFits()
}

func pasteOf(text string) tea.PasteMsg { return tea.PasteMsg{Content: text} }

func TestInspectorMeta_AKeyAppearingWhileItIsBeingAddedDrawsOneEditor(t *testing.T) {
	h := withMeta(t, nil)
	h.keys("M")
	h.typeText("ticket")
	h.keys("enter")
	h.be.items[0].Meta = domain.Meta{"ticket": "ENG-1"}
	h.keys("ctrl+r")
	rows := 0
	for _, r := range h.m.hits.regions {
		if r.target.kind == hitInspectorEditor {
			rows++
		}
	}
	if rows != 1 {
		t.Fatalf("%d editor rows drawn, want 1:\n%s", rows, h.screen())
	}
}
