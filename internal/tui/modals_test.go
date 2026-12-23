package tui

import (
	"github.com/charmbracelet/colorprofile"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/zion-off/blanc/internal/domain"
)

func TestInputModal_TrimsAndValidates(t *testing.T) {
	var got string
	m := newInputModal(newTheme(themeDark, nil, cornersRounded), inputSpec{title: "T", hint: "h", initial: "  "}, func(_ *saveState, v string) tea.Cmd { got = v; return nil })
	stack := &modalStack{}
	stack.push(m)
	if stack.update(keyMsg("enter")); !stack.open() || m.save.failure() == "" {
		t.Fatal("blank input must be rejected with a message")
	}
	stack.update(keyMsg("a"))
	if m.save.failure() != "" {
		t.Error("typing should clear the error")
	}
	stack.update(keyMsg("b"))
	if stack.update(keyMsg("enter")); stack.open() || got != "ab" {
		t.Errorf("submit got %q, open %v", got, stack.open())
	}
}

func TestInputModal_AllowEmptyForClearing(t *testing.T) {
	called := false
	m := newInputModal(newTheme(themeDark, nil, cornersRounded), inputSpec{title: "T", hint: "h", initial: "x", allowEmpty: true}, func(_ *saveState, v string) tea.Cmd { called = v == ""; return nil })
	m.update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	if _, done := m.update(keyMsg("enter")); !done || !called {
		t.Error("empty value should be accepted when allowed")
	}
}

func TestConfirmModal_Keys(t *testing.T) {
	th := newTheme(themeDark, nil, cornersRounded)
	for key, wantConfirm := range map[string]bool{"y": true, "enter": true, "n": false, "esc": false, "q": false} {
		confirmed := false
		m := newConfirmModal(th, confirmSpec{title: "T", message: "message", confirm: "Delete"}, discardLog(), func(*saveState) tea.Cmd { confirmed = true; return nil })
		_, done := m.update(keyMsg(key))
		if !done || confirmed != wantConfirm {
			t.Errorf("key %q: done=%v confirmed=%v", key, done, confirmed)
		}
	}
	m := newConfirmModal(th, confirmSpec{title: "T", message: "message", confirm: "Delete"}, discardLog(), func(*saveState) tea.Cmd { return nil })
	if _, done := m.update(keyMsg("x")); done {
		t.Error("unrelated keys must not close the dialog")
	}
}

func TestPickerModal_KeysAndBounds(t *testing.T) {
	picked := -1
	opts := []pickerOption{{label: "a"}, {label: "b"}, {label: "c"}}
	m := newPickerModal(newTheme(themeDark, nil, cornersRounded), "T", opts, 0, func(_ *noticeSave, i int) tea.Cmd { picked = i; return nil })
	m.update(keyMsg("k"))
	if m.cursor != 0 {
		t.Error("cursor must not go above the first row")
	}
	m.update(keyMsg("G"))
	m.update(keyMsg("j"))
	if m.cursor != 2 {
		t.Errorf("cursor = %d", m.cursor)
	}
	if _, done := m.update(keyMsg("enter")); !done || picked != 2 {
		t.Errorf("picked=%d done=%v", picked, done)
	}
}

func TestPickerModal_WhileLoadingOnlyClosesAndThenFills(t *testing.T) {
	closed := 0
	m := newLoadingPickerModal(newTheme(themeDark, nil, cornersRounded), "T", func() { closed++ })
	if view := ansi.Strip(m.view()); !strings.Contains(view, "Loading…") || lineCount(view) != 1+boxChromeH {
		t.Fatalf("loading picker:\n%s", view)
	}
	for _, k := range []string{"j", "k", "down", "up", "g", "G", "enter", "space"} {
		if _, done := m.update(keyMsg(k)); done {
			t.Fatalf("%s closed the loading picker", k)
		}
	}
	if _, done := m.update(modalMouse{x: 3, y: pickerFirstRow, kind: mousePress}); done {
		t.Fatal("clicking the loading row closed the picker")
	}
	stack := &modalStack{}
	stack.push(m)
	stack.update(keyMsg("q"))
	if stack.open() || closed != 1 {
		t.Fatalf("q: open %t, closed %d times", stack.open(), closed)
	}
	stack.push(m)
	stack.cancelTop()
	if stack.open() || closed != 2 {
		t.Fatalf("a click outside: open %t, closed %d times", stack.open(), closed)
	}
	picked, stale := -1, 0
	filled := newLoadingPickerModal(newTheme(themeDark, nil, cornersRounded), "T", func() { stale++ })
	filled.fill([]pickerOption{{label: "a"}, {label: "b"}}, 0, func(_ *noticeSave, i int) tea.Cmd { picked = i; return nil })
	stack.push(filled)
	stack.cancelTop()
	if stale != 0 {
		t.Fatal("closing a filled picker cancelled the work that filled it")
	}
	if filled.loading || filled.glyphs {
		t.Fatalf("filled picker: loading %t, glyph column %t", filled.loading, filled.glyphs)
	}
	if _, done := filled.update(keyMsg("j")); done || filled.cursor != 1 {
		t.Fatalf("j on the filled picker: cursor %d", filled.cursor)
	}
	if _, done := filled.update(keyMsg("enter")); !done || picked != 1 {
		t.Fatalf("enter on the filled picker: picked %d, done %t", picked, done)
	}
	filled.fill([]pickerOption{{label: "a", glyph: "●"}, {label: "b"}}, 1, func(*noticeSave, int) tea.Cmd { return nil })
	if !filled.glyphs || filled.cursor != 1 {
		t.Fatalf("refilled picker: glyph column %t, cursor %d", filled.glyphs, filled.cursor)
	}
}

func TestPickerModal_ScrollsWhenLong(t *testing.T) {
	opts := make([]pickerOption, 30)
	for i := range opts {
		opts[i] = pickerOption{label: "row"}
	}
	m := newPickerModal(newTheme(themeDark, nil, cornersRounded), "T", opts, 25, func(*noticeSave, int) tea.Cmd { return nil })
	if m.vp.offset == 0 {
		t.Error("starting on a far row should scroll it into view")
	}
	if n := strings.Count(m.view(), "\n") + 1; n != pickerMaxRows+4 {
		t.Errorf("picker height = %d, want %d", n, pickerMaxRows+4)
	}
}

func TestPickerModal_FitsShortTerminalsAndKeepsTheCursorVisible(t *testing.T) {
	be := manyLists(16)
	h := newHarnessWith(t, be, harnessOpts{width: minScreenWidth, height: minScreenHeight})
	h.keys("m")
	picker, ok := h.m.ov.modals.top().(*pickerModal)
	if !ok {
		t.Fatalf("top dialog is %T", h.m.ov.modals.top())
	}
	if n := lineCount(picker.view()); n > minScreenHeight {
		t.Fatalf("picker is %d rows tall in a %d row terminal", n, minScreenHeight)
	}
	h.keys("G")
	if !strings.Contains(modalText(h), picker.options[len(picker.options)-1].label) {
		t.Fatalf("the last option is not visible after G:\n%s", h.screen())
	}
	h.send(tea.WindowSizeMsg{Width: 120, Height: 40})
	if picker.rows() != pickerMaxRows {
		t.Fatalf("rows = %d after growing, want %d", picker.rows(), pickerMaxRows)
	}
}

func TestHelpModal_Scrolls(t *testing.T) {
	km := newKeymap(nil, discardLog())
	m := newHelpModal(newTheme(themeDark, nil, cornersRounded), km.helpSections(), 8, 120)
	first := m.view()
	m.update(keyMsg("j"))
	m.update(keyMsg("j"))
	if m.view() == first {
		t.Error("scrolling should change the visible window")
	}
	if strings.Count(m.view(), "\n")+1 != 8+4 {
		t.Errorf("help height = %d", strings.Count(m.view(), "\n")+1)
	}
	if _, done := m.update(keyMsg("esc")); !done {
		t.Error("esc closes help")
	}
}

func TestHelpSections_ListEffectiveKeys(t *testing.T) {
	km := newKeymap(map[string][]string{nameToggleDone: {"t"}, nameHelp: {}}, discardLog())
	keys := map[string][]string{}
	for _, s := range km.helpSections() {
		for _, e := range s.entries {
			keys[e.desc] = e.keys
		}
	}
	if got := keys["Toggle done"]; !slices.Equal(got, []string{"t"}) {
		t.Errorf("help lists %q for Toggle done, want the overridden key", got)
	}
	if got, ok := keys["Show this help"]; !ok || len(got) != 0 {
		t.Errorf("an unbound action keeps its entry with no keys, got %q (listed %t)", got, ok)
	}
}

func TestChooserModal_HeightDoesNotExceedTheCap(t *testing.T) {
	be := manyLists(30)
	h := newHarnessWith(t, be, harnessOpts{width: 120, height: 40})
	h.keys("v")
	top := h.m.ov.modals.top().view()
	if n := lineCount(top); n > chooserMaxRows+6 {
		t.Fatalf("chooser height = %d", n)
	}
}

func TestChooserModal_ClickTogglesAndFooterButtonsWork(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("v")
	box := h.m.modalRect()
	h.click(box.x+boxInsetX+4, box.y+boxInsetY+chooserFirstRow)
	if h.m.ws.isShown(1) {
		t.Fatalf("clicking the first row must hide Work, shown = %v", h.m.ws.shown)
	}
}

func TestModal_IsCompositedOverTheScreenWithoutChangingItsSize(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{width: 160, height: 60})
	before := lineCount(h.m.frame)
	h.keys("?")
	if got := lineCount(h.m.frame); got != before {
		t.Fatalf("frame height %d -> %d", before, got)
	}
	h.requireText("Keyboard shortcuts")
	h.requireText("1 Work")
}

func TestClickTracker_DoubleClicks(t *testing.T) {
	now := testTime
	c := newClickTracker(func() time.Time { return now })
	if c.register(3, 4) != 1 || c.register(3, 4) != 2 {
		t.Fatal("second quick click is a double click")
	}
	if c.register(3, 4) != 3 {
		t.Error("third quick click keeps counting")
	}
	if c.register(5, 4) != 1 {
		t.Error("another cell resets")
	}
	now = now.Add(doubleClickWindow + time.Millisecond)
	if c.register(5, 4) != 1 {
		t.Error("a slow click resets")
	}
}

func TestSlugify(t *testing.T) {
	cases := map[string]string{
		"In review":      "in-review",
		"  QA / Staging": "qa-staging",
		"123":            "s-123",
		"Über":           "ber",
		"":               "s-",
	}
	for in, want := range cases {
		if got := slugify(in); got != want {
			t.Errorf("slugify(%q) = %q, want %q", in, got, want)
		}
		if _, err := domain.NewStatus(slugify(in), in, domain.CategoryOpen); err != nil {
			t.Errorf("slug of %q is not a valid key: %v", in, err)
		}
	}
	if long := slugify(strings.Repeat("abc ", 30)); len(long) > 32 || strings.HasSuffix(long, "-") {
		t.Errorf("long slug = %q", long)
	}
}

func TestNotes_EditorButtonsAreClickable(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("N")
	h.typeText("hello")
	box := h.m.modalRect()
	view := splitLines(ansiStrip(h.m.ov.modals.top().view()))
	row, col := -1, -1
	for i, line := range view {
		if c := strings.Index(line, "Save"); c >= 0 {
			row, col = i, len([]rune(line[:c]))
		}
	}
	if row < 0 {
		t.Fatalf("no Save button in the editor:\n%s", strings.Join(view, "\n"))
	}
	h.click(box.x+col+1, box.y+row)
	if be.items[0].Notes != "hello" {
		t.Fatalf("notes = %q", be.items[0].Notes)
	}
}

func TestNotes_EditorKeepsAllKeysForTyping(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("N")
	h.typeText("qzc?")
	if h.m.ws.maxed != 0 || len(h.m.ws.shown) != 3 {
		t.Fatal("shortcut keys leaked while editing notes")
	}
}

func TestInputModal_HasNoPromptAndFillsTheField(t *testing.T) {
	th := newTheme(themeDark, nil, cornersSquare)
	m := newInputModal(th, inputSpec{title: "New item"}, func(*saveState, string) tea.Cmd { return nil })
	view := ansi.Strip(m.view())
	if strings.Contains(view, "›") {
		t.Errorf("input field must not show a prompt glyph:\n%s", view)
	}
	rows := m.field(false)
	if len(rows) != 1+2*inputFieldPadRows {
		t.Fatalf("field rows = %d", len(rows))
	}
	if field := strings.Join(rows, "\n"); !strings.Contains(field, "48;") && !th.noColor() {
		t.Errorf("input field must carry a background color: %q", field)
	}
	if !strings.Contains(ansi.Strip(rows[0]), lowerHalfBlock) || !strings.Contains(ansi.Strip(rows[len(rows)-1]), upperHalfBlock) {
		t.Errorf("the field must extend half a row above and below the text: %q", rows)
	}
}

func TestModal_IsCenteredOverTheFocusedCard(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{width: 150, height: 30})
	h.keys("l", "l")
	h.keys("r")
	box := h.m.modalRect()
	cell, ok := h.m.ws.cellFor(h.m.ws.focus)
	if !ok {
		t.Fatal("focused card has no cell")
	}
	center := box.x + box.w/2
	if center < cell.x || center >= cell.x+cell.w {
		t.Errorf("modal center %d is outside the focused card columns [%d,%d)", center, cell.x, cell.x+cell.w)
	}
	if h.m.ws.focus.list() == h.m.ws.shown[0] {
		t.Fatal("test needs a card other than the first")
	}
}

func TestModal_TallerThanTheCardStaysCenteredOnItsColumn(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{width: 300, height: 40})
	h.keys("l", "N")
	box := h.m.modalRect()
	cell, ok := h.m.ws.cellFor(h.m.ws.focus)
	if !ok || box.h <= cell.h || box.w > cell.w {
		t.Fatalf("setup: the dialog (%dx%d) must be taller and no wider than the card (%dx%d)", box.w, box.h, cell.w, cell.h)
	}
	if center := box.x + box.w/2; center < cell.x || center >= cell.x+cell.w {
		t.Errorf("modal center %d is outside the focused card columns [%d,%d)", center, cell.x, cell.x+cell.w)
	}
}

func TestHelpModal_IsCenteredOnTheTerminalEvenWhenItFitsTheFocusedCard(t *testing.T) {
	be := newFakeBackend()
	be.seedList("Long", strings.Fields(strings.Repeat("item ", 30))...)
	h := newHarnessWith(t, be, harnessOpts{width: 300, height: 70})
	cell, ok := h.m.ws.cellFor(h.m.ws.focus)
	if !ok {
		t.Fatal("focused card has no cell")
	}
	h.keys("?")
	box := h.m.modalRect()
	if box.w > cell.w || box.h > cell.h {
		t.Fatalf("the help (%dx%d) must fit the focused card (%dx%d) for this test to mean anything", box.w, box.h, cell.w, cell.h)
	}
	if got, want := box.x, (300-box.w)/2; got != want {
		t.Errorf("help x = %d, want terminal-centered %d", got, want)
	}
	if got, want := box.y, (70-box.h)/2; got != want {
		t.Errorf("help y = %d, want terminal-centered %d", got, want)
	}
}

func TestInputModal_ClickingOKSubmits(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{width: 150, height: 30})
	h.keys("e")
	for _, r := range "Call dentist" {
		h.keys(string(r))
	}
	h.clickButton("OK")
	if h.m.ov.modals.open() {
		t.Fatalf("clicking OK must close the dialog:\n%s", h.screen())
	}
	h.requireText("Call dentist")
}

func TestHelpModal_ShowsEachKeyAsItsOwnChip(t *testing.T) {
	th := newTheme(themeDark, nil, cornersSquare)
	m := newHelpModal(th, []helpSection{{title: "General", entries: []helpEntry{
		{keys: []string{"l", "right", "tab"}, desc: "Focus the next card"},
		{desc: "Show this help"},
	}}}, 20, 120)
	view := ansi.Strip(m.view())
	for _, want := range []string{"General", " l ", " right ", " tab ", "Focus the next card", "(unbound)", "esc to close"} {
		if !strings.Contains(view, want) {
			t.Errorf("help lacks %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "l / right") {
		t.Errorf("keys must not be joined with slashes:\n%s", view)
	}
}

func TestHelpModal_FitsNarrowTerminals(t *testing.T) {
	km := newKeymap(nil, discardLog())
	for _, width := range []int{40, 60, 80} {
		m := newHelpModal(newTheme(themeDark, nil, cornersSquare), km.helpSections(), 10, width)
		if got := textWidthMax(m.view()); got > width {
			t.Errorf("help is %d columns wide in a %d column terminal", got, width)
		}
		if view := ansi.Strip(m.view()); !strings.Contains(view, "…") && width < 80 {
			t.Errorf("long descriptions must be truncated with an ellipsis at width %d:\n%s", width, view)
		}
	}
}

func TestHelpModal_IsBorderlessOnItsOwnSurfaceInColor(t *testing.T) {
	th := newTheme(themeDark, nil, cornersSquare)
	km := newKeymap(nil, discardLog())
	m := newHelpModal(th, km.helpSections(), 10, 120)
	plain := ansi.Strip(m.view())
	for _, glyph := range []string{"┌", "┐", "└", "┘", "│", "╭", "╮", "╰", "╯"} {
		if strings.Contains(plain, glyph) {
			t.Fatalf("help must not draw a border, found %q:\n%s", glyph, plain)
		}
	}
	if th.fillOnCard == th.card {
		t.Fatal("the help surface must differ from the card color")
	}
	lines := splitLines(m.view())
	if len(lines) != 10+4 || textWidthMax(m.view()) != m.contentW+boxChromeW {
		t.Errorf("help is %dx%d, want %dx%d", textWidthMax(m.view()), len(lines), m.contentW+boxChromeW, 14)
	}
}

func TestHelpModal_KeepsItsBorderWithoutColor(t *testing.T) {
	th := newTheme(themeDark, nil, cornersSquare)
	th.setProfile(colorprofile.ASCII)
	km := newKeymap(nil, discardLog())
	m := newHelpModal(th, km.helpSections(), 10, 120)
	if !strings.Contains(ansi.Strip(m.view()), "│") {
		t.Fatalf("without color the border is the only edge:\n%s", ansi.Strip(m.view()))
	}
}

func helpWithSearch(width int) *helpModal {
	th := newTheme(themeDark, nil, cornersSquare)
	return newHelpModal(th, []helpSection{
		{title: "General", entries: []helpEntry{{keys: []string{"q", "ctrl+c"}, desc: "Quit"}, {keys: []string{"?"}, desc: "Show this help"}}},
		{title: "Items", entries: []helpEntry{{keys: []string{"x", "space"}, desc: "Toggle done"}, {keys: []string{"dd"}, desc: "Delete the item"}}},
	}, 20, width)
}

func typeInto(m *helpModal, text string) {
	for _, r := range text {
		m.update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

func TestHelpModal_SearchFiltersByKeyDescriptionAndSection(t *testing.T) {
	m := helpWithSearch(120)
	height := lineCount(m.view())
	m.update(keyMsg("/"))
	typeInto(m, "CTRL")
	view := ansi.Strip(m.view())
	if !strings.Contains(view, "Quit") || strings.Contains(view, "Toggle done") || strings.Contains(view, "Items") {
		t.Fatalf("searching a key must keep only its entries:\n%s", view)
	}
	if lineCount(m.view()) != height {
		t.Errorf("the dialog height changed from %d to %d while searching", height, lineCount(m.view()))
	}

	m.update(keyMsg("ctrl+u"))
	typeInto(m, "delete")
	if view := ansi.Strip(m.view()); !strings.Contains(view, "Delete the item") || strings.Contains(view, "Quit") {
		t.Fatalf("searching a description must filter it:\n%s", view)
	}

	m.update(keyMsg("ctrl+u"))
	typeInto(m, "general")
	if view := ansi.Strip(m.view()); !strings.Contains(view, "Show this help") || strings.Contains(view, "Toggle done") {
		t.Fatalf("a section title keeps all of its entries:\n%s", view)
	}

	m.update(keyMsg("ctrl+u"))
	typeInto(m, "zzz")
	if view := ansi.Strip(m.view()); !strings.Contains(view, "No shortcuts match “zzz”.") {
		t.Fatalf("an empty result must say so:\n%s", view)
	}
}

func TestHelpModal_SearchKeysDoNotActAsCommandsWhileTyping(t *testing.T) {
	m := helpWithSearch(120)
	m.update(keyMsg("/"))
	for _, k := range []string{"q", "j", "?", "g"} {
		if _, done := m.update(keyMsg(k)); done {
			t.Fatalf("%q closed the dialog while typing", k)
		}
	}
	if got := string(m.query); got != "qj?g" {
		t.Errorf("query = %q", got)
	}
	m.update(keyMsg("backspace"))
	if got := string(m.query); got != "qj?" {
		t.Errorf("backspace left %q", got)
	}
}

func TestHelpModal_EscapeUnwindsSearchBeforeClosing(t *testing.T) {
	m := helpWithSearch(120)
	m.update(keyMsg("/"))
	typeInto(m, "quit")
	m.update(keyMsg("enter"))
	if m.typing || string(m.query) != "quit" {
		t.Fatalf("enter must keep the filter, typing=%v query=%q", m.typing, string(m.query))
	}
	if _, done := m.update(keyMsg("esc")); done || len(m.query) != 0 {
		t.Fatalf("first esc must clear the filter, query=%q", string(m.query))
	}
	if _, done := m.update(keyMsg("esc")); !done {
		t.Fatal("esc with no filter closes the dialog")
	}

	m = helpWithSearch(120)
	m.update(keyMsg("/"))
	typeInto(m, "x")
	if _, done := m.update(keyMsg("esc")); done || m.typing || len(m.query) != 0 {
		t.Fatal("esc while typing must clear the search and keep the dialog open")
	}
}

func TestHelpModal_ClickingTheSearchRowStartsTyping(t *testing.T) {
	m := helpWithSearch(120)
	m.update(modalMouse{x: 3, y: helpSearchRow, kind: mousePress})
	if !m.typing {
		t.Fatal("clicking the search row must start typing")
	}
}

func TestHelpModal_SearchFieldHasHalfRowPaddingAboveAndBelow(t *testing.T) {
	m := helpWithSearch(120)
	lines := splitLines(ansi.Strip(m.view()))
	first := helpSearchRow + boxInsetY
	top, field, bottom := lines[first], lines[first+1], lines[first+2]
	if !strings.Contains(top, strings.Repeat(lowerHalfBlock, m.contentW)) || !strings.Contains(bottom, strings.Repeat(upperHalfBlock, m.contentW)) {
		t.Fatalf("the field needs half block rows around it:\n%s\n%s\n%s", top, field, bottom)
	}
	if !strings.Contains(field, "  / Search shortcuts") {
		t.Errorf("the field text must be inset: %q", field)
	}
}

func TestHelpModal_SearchMatchesIndividualKeys(t *testing.T) {
	km := newKeymap(nil, discardLog())
	m := newHelpModal(newTheme(themeDark, nil, cornersSquare), km.helpSections(), 80, 160)
	m.update(keyMsg("/"))
	typeInto(m, "/")
	view := ansi.Strip(m.view())
	for _, spec := range actionSpecs {
		want := slices.Contains(spec.keys, "/")
		if got := strings.Contains(view, spec.desc); got != want {
			t.Errorf("searching / shows %q = %t, want %t:\n%s", spec.desc, got, want, view)
		}
	}
}

func TestInputModal_FitsTheSmallestTerminals(t *testing.T) {
	for _, w := range []int{40, 41, 42, 43} {
		t.Run(itoa(w), func(t *testing.T) {
			be := newFakeBackend()
			be.seedList("Work", "alpha")
			h := newHarnessWith(t, be, harnessOpts{width: w, height: minScreenHeight})
			h.keys("e")
			if got := textWidthMax(h.m.ov.modals.top().view()); got > w {
				t.Fatalf("dialog is %d columns wide in a %d column terminal", got, w)
			}
			box := h.m.modalRect()
			if box.x < 0 || box.x+box.w > w {
				t.Fatalf("dialog spans columns %d to %d in a %d column terminal:\n%s", box.x, box.x+box.w, w, h.screen())
			}
			h.clickButton("OK")
			if h.m.ov.modals.open() {
				t.Fatalf("clicking OK must close the dialog:\n%s", h.screen())
			}
		})
	}
}

func TestInputModal_LongValueFitsAfterShrinking(t *testing.T) {
	title := strings.Repeat("abcdefghij", 6) + "END"
	be := newFakeBackend()
	be.seedList("Work", title)
	h := newHarnessWith(t, be, harnessOpts{width: 100, height: 20})
	h.keys("e")
	h.send(tea.WindowSizeMsg{Width: 40, Height: 10})
	if got := textWidthMax(h.m.ov.modals.top().view()); got > 40 {
		t.Fatalf("dialog is %d columns wide after shrinking to 40", got)
	}
	if !strings.Contains(modalText(h), "END") {
		t.Fatalf("the field does not show the end of the value:\n%s", h.screen())
	}
}

func TestNotes_EditorShowsEveryCharacterOnANarrowTerminal(t *testing.T) {
	note := strings.Repeat("0123456789", 6) + "ND"
	be := newFakeBackend()
	be.seedList("Work", "alpha")
	be.items[0].Notes = note
	h := newHarnessWith(t, be, harnessOpts{width: 56, height: 20})
	h.keys("N")
	text := strings.NewReplacer("│", "", " ", "", "\n", "").Replace(modalText(h))
	if !strings.Contains(text, note) {
		t.Fatalf("the editor hides part of the note:\n%s", h.screen())
	}
}

func TestNotes_EditorButtonsStayOnShortTerminals(t *testing.T) {
	for _, size := range [][2]int{{60, 14}, {60, 12}, {minScreenWidth, minScreenHeight}} {
		t.Run(itoa(size[0])+"x"+itoa(size[1]), func(t *testing.T) {
			be := newFakeBackend()
			be.seedList("Work", "alpha")
			h := newHarnessWith(t, be, harnessOpts{width: size[0], height: size[1]})
			h.keys("N")
			h.typeText("hello")
			if got := lineCount(h.m.ov.modals.top().view()); got > size[1] {
				t.Fatalf("editor is %d rows high in a %d row terminal", got, size[1])
			}
			row, col := -1, -1
			for y, line := range splitLines(h.screen()) {
				if c := strings.Index(line, " Save "); c >= 0 {
					row, col = y, textWidth(line[:c])
				}
			}
			if row < 0 {
				t.Fatalf("no Save button on screen:\n%s", h.screen())
			}
			h.click(col+2, row)
			if got := be.items[0].Notes; got != "hello" {
				t.Fatalf("notes = %q after clicking Save", got)
			}
		})
	}
}

func modalText(h *harness) string {
	box := h.m.modalRect()
	lines := splitLines(h.screen())
	var out []string
	for y := box.y; y < box.y+box.h && y < len(lines); y++ {
		out = append(out, ansi.Cut(lines[y], box.x, box.x+box.w))
	}
	return strings.Join(out, "\n")
}

func TestHelpModal_ShortensAKeySequenceWiderThanTheColumn(t *testing.T) {
	be := newFakeBackend()
	be.seedList("Work", "alpha")
	h := newHarnessWith(t, be, harnessOpts{width: minScreenWidth, height: 40, overrides: map[string][]string{nameToggleDone: {"ctrl+x ctrl+c ctrl+q"}}})
	h.keys("?")
	m := h.m.ov.modals.top().(*helpModal)
	if got := textWidthMax(m.view()); got > minScreenWidth {
		t.Fatalf("help is %d columns wide in a %d column terminal:\n%s", got, minScreenWidth, ansi.Strip(m.view()))
	}
	for _, s := range m.sections {
		for _, e := range s.entries {
			first := ansi.Strip(m.entryLines(e)[0])
			want := e.desc
			if textWidth(want) > helpMinDesc {
				want = ansi.Truncate(want, helpMinDesc-1, "")
			}
			if !strings.Contains(first, want) {
				t.Errorf("%q keeps fewer than %d columns of its description: %q", e.desc, helpMinDesc, first)
			}
			if e.desc == "Toggle done" && (strings.Contains(first, "ctrl+q") || !strings.Contains(first, "…")) {
				t.Errorf("the key sequence must be shortened with an ellipsis: %q", first)
			}
		}
	}
}

func TestHelpModal_WrapsLongKeyListsOnNarrowTerminals(t *testing.T) {
	keys := []string{"x", "space", "ctrl+x", "ctrl+t", "t", "y"}
	be := newFakeBackend()
	be.seedList("Work", "alpha")
	h := newHarnessWith(t, be, harnessOpts{width: minScreenWidth, height: 40, overrides: map[string][]string{nameToggleDone: keys}})
	h.keys("?", "/")
	h.typeText("toggle")
	view := h.m.ov.modals.top().view()
	if got := textWidthMax(view); got > minScreenWidth {
		t.Fatalf("help is %d columns wide in a %d column terminal:\n%s", got, minScreenWidth, ansi.Strip(view))
	}
	plain := ansi.Strip(view)
	if !strings.Contains(plain, "Toggle done") {
		t.Fatalf("the description of the long key list is cut:\n%s", plain)
	}
	for _, k := range keys {
		if !strings.Contains(plain, " "+k+" ") {
			t.Errorf("key %q is not shown whole:\n%s", k, plain)
		}
	}
}

func TestDialogs_ActionButtonsAreRightAligned(t *testing.T) {
	th := newTheme(themeDark, nil, cornersSquare)
	noop := func(*saveState, string) tea.Cmd { return nil }
	input := newInputModal(th, inputSpec{title: "Rename"}, noop)
	notes := newNotesModal(th, "Notes", "", noop, func(modal) {})
	confirm := newConfirmModal(th, confirmSpec{title: "Delete", message: "Sure?", confirm: "Delete"}, discardLog(), func(*saveState) tea.Cmd { return nil })
	form, _ := itemForm(nil)
	assign, _ := assignDialog("", nil)
	for name, dialog := range map[string]struct {
		bar   *buttonBar
		view  func() string
		width int
	}{
		"input":   {input.bar, input.view, input.width},
		"notes":   {notes.bar, notes.view, notes.width},
		"confirm": {confirm.bar, confirm.view, confirmContentWidth},
		"form":    {form.bar, form.view, form.width},
		"assign":  {assign.prompt.bar, assign.view, assign.prompt.width},
	} {
		t.Run(name, func(t *testing.T) {
			dialog.view()
			last := dialog.bar.spans[len(dialog.bar.spans)-1]
			if last.end != dialog.width {
				t.Errorf("the last button ends at column %d, want the dialog's right edge %d", last.end, dialog.width)
			}
			if dialog.bar.spans[0].start <= 0 {
				t.Errorf("the first button starts at column %d, want it right of the left edge", dialog.bar.spans[0].start)
			}
		})
	}
}
