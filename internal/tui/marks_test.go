package tui

import (
	"context"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

type markedChange struct {
	name   string
	start  func(h checkedHarness)
	change func(h checkedHarness)
	marked func(h checkedHarness) bool
	saved  func(h checkedHarness) bool
	shown  func(h checkedHarness) bool
}

func (h checkedHarness) titles(list string) []string {
	h.t.Helper()
	items, err := h.svc.Items.ByList(context.Background(), h.list(list).ID, domain.ItemFilter{})
	if err != nil {
		h.t.Fatal(err)
	}
	titles := make([]string, len(items))
	for i, it := range items {
		titles[i] = it.Title
	}
	return titles
}

func (h checkedHarness) rowText(title string) string {
	h.t.Helper()
	return h.rowTextOf(h.item(title).ID)
}

func rowMarked(title string) func(h checkedHarness) bool {
	return func(h checkedHarness) bool { return strings.Contains(h.rowText(title), pendingGlyph) }
}

func rowEndsWith(title, text string) func(h checkedHarness) bool {
	return func(h checkedHarness) bool { return strings.HasSuffix(strings.TrimSpace(h.rowText(title)), text) }
}

func dragRowAsync(title, onto string) func(h checkedHarness) {
	return func(h checkedHarness) {
		src := h.regionOf(hitRow, forItem(h.item(title).ID))
		dst := h.regionOf(hitRow, forItem(h.item(onto).ID))
		h.press(src.x+4, src.y)
		h.drag(dst.x+4, dst.y)
		h.sendAsync(tea.MouseReleaseMsg{X: dst.x + 4, Y: dst.y, Button: tea.MouseLeft})
	}
}

func noStart(checkedHarness) {}

func addTicket(h checkedHarness) {
	d := named(h.t, inspectorFields, "metadata")
	d.open(h)
	for _, key := range d.submit {
		h.pressAsync(key)
	}
	h.awaitAll(reloadAfterSave, is[jobGraceMsg])
	if h.m.ov.editor.active() || h.item("w1").Meta["ticket"] != "ENG-1" {
		h.t.Fatalf("the ticket was not saved:\n%s", h.screen())
	}
}

func archiveHomeAndOpenArchived(h checkedHarness) {
	h.keys("l")
	h.pressAsync("Z")
	h.awaitAll(reloadAfterSave, is[jobGraceMsg])
	h.keys("V")
}

func archivedRow(h checkedHarness, name string) (string, bool) {
	for _, line := range splitLines(h.screen()) {
		if strings.Contains(line, name) && strings.Contains(line, itemCount(1)) {
			return line, true
		}
	}
	return "", false
}

func ticketMarked(h checkedHarness) bool {
	for _, line := range splitLines(h.screen()) {
		if strings.Contains(line, "ticket") {
			return strings.Contains(line, pendingGlyph) && !strings.Contains(line, metaRemoveGlyph)
		}
	}
	return false
}

func w1BelowW2(h checkedHarness) bool { return slices.Equal(h.titles("Work"), []string{"w2", "w1"}) }

func w1DrawnBelowW2(h checkedHarness) bool { return h.rowOf("w2") < h.rowOf("w1") }

var changesWithoutADialog = []markedChange{
	{
		name:   "toggle done",
		start:  noStart,
		change: func(h checkedHarness) { h.pressAsync("x") },
		marked: rowMarked("w1"),
		saved:  func(h checkedHarness) bool { return h.item("w1").Status == domain.StatusDone },
		shown:  rowEndsWith("w1", "Done"),
	},
	{
		name:   "status popover",
		start:  func(h checkedHarness) { h.keys("s", "j") },
		change: func(h checkedHarness) { h.pressAsync("enter") },
		marked: rowMarked("w1"),
		saved:  func(h checkedHarness) bool { return h.item("w1").Status == "in-progress" },
		shown:  rowEndsWith("w1", "In progress"),
	},
	{
		name:   "reorder",
		start:  noStart,
		change: func(h checkedHarness) { h.pressAsync("J") },
		marked: rowMarked("w1"),
		saved:  w1BelowW2,
		shown:  w1DrawnBelowW2,
	},
	{
		name:   "reorder up",
		start:  func(h checkedHarness) { h.keys("j") },
		change: func(h checkedHarness) { h.pressAsync("K") },
		marked: rowMarked("w2"),
		saved:  w1BelowW2,
		shown:  w1DrawnBelowW2,
	},
	{
		name:   "a click on a status",
		start:  func(h checkedHarness) { h.clickRegion(hitRowStatus, forItem(h.item("w1").ID)); h.keys("j") },
		change: func(h checkedHarness) { h.pressAsync("enter") },
		marked: rowMarked("w1"),
		saved:  func(h checkedHarness) bool { return h.item("w1").Status == "in-progress" },
		shown:  rowEndsWith("w1", "In progress"),
	},
	{
		name: "a click on a status in the inspector",
		start: func(h checkedHarness) {
			h.keys("z")
			h.clickRegion(hitInspectorStatus, nil)
			h.keys("j")
		},
		change: func(h checkedHarness) { h.pressAsync("enter") },
		marked: rowMarked("w1"),
		saved:  func(h checkedHarness) bool { return h.item("w1").Status == "in-progress" },
		shown:  rowEndsWith("w1", "In progress"),
	},
	{
		name:   "drag within a list",
		start:  noStart,
		change: dragRowAsync("w1", "w2"),
		marked: rowMarked("w1"),
		saved:  w1BelowW2,
		shown:  w1DrawnBelowW2,
	},
	{
		name:   "drag to another list",
		start:  noStart,
		change: dragRowAsync("w1", "h1"),
		marked: rowMarked("w1"),
		saved:  func(h checkedHarness) bool { return h.item("w1").ListID == h.list("Home").ID },
		shown: func(h checkedHarness) bool {
			return h.hasRegion(hitRow, func(t hitTarget) bool { return t.item == h.item("w1").ID && t.list == h.list("Home").ID })
		},
	},
	{
		name:   "remove metadata",
		start:  addTicket,
		change: func(h checkedHarness) { h.clickAsync(hitInspectorMetaRemove, nil) },
		marked: ticketMarked,
		saved: func(h checkedHarness) bool {
			_, has := h.item("w1").Meta["ticket"]
			return !has
		},
		shown: func(h checkedHarness) bool { return !h.contains("ticket") },
	},
	{
		name:   "archive a list",
		start:  noStart,
		change: func(h checkedHarness) { h.pressAsync("Z") },
		marked: func(h checkedHarness) bool { return h.contains("Work " + pendingGlyph) },
		saved:  func(h checkedHarness) bool { return h.list("Work").Archived },
		shown:  func(h checkedHarness) bool { return !h.hasRegion(hitCardHeader, forList(h.list("Work").ID)) },
	},
	{
		name:   "the archive button on a card",
		start:  noStart,
		change: func(h checkedHarness) { h.clickAsync(hitCardArchive, forList(h.list("Work").ID)) },
		marked: func(h checkedHarness) bool { return h.contains("Work " + pendingGlyph) },
		saved:  func(h checkedHarness) bool { return h.list("Work").Archived },
		shown:  func(h checkedHarness) bool { return !h.hasRegion(hitCardHeader, forList(h.list("Work").ID)) },
	},
	{
		name:   "restore a list",
		start:  archiveHomeAndOpenArchived,
		change: func(h checkedHarness) { h.pressAsync("enter") },
		marked: func(h checkedHarness) bool {
			line, ok := archivedRow(h, "Home")
			return ok && strings.Contains(line, pendingGlyph) && !strings.Contains(line, strings.TrimSpace(restoreLabel))
		},
		saved: func(h checkedHarness) bool { return !h.list("Home").Archived },
		shown: func(h checkedHarness) bool {
			_, listed := archivedRow(h, "Home")
			return !listed
		},
	},
}

func TestMarks_AChangeWithoutADialogMarksWhatItChanges(t *testing.T) {
	for _, c := range changesWithoutADialog {
		t.Run(c.name, func(t *testing.T) { checkMarkOutcomes(t, c) })
	}
}

func checkMarkOutcomes(t *testing.T, c markedChange) {
	t.Run("slow save", func(t *testing.T) {
		h := newCheckedHarness(t, harnessOpts{})
		c.start(h)
		release := h.holdChecks()
		h.checker.Answer(app.Verdict{}, app.Report{Source: "claude", Text: "Looking up session abc"})
		c.change(h)
		h.settleFor(app.LoadingGrace / 2)
		if c.marked(h) {
			t.Errorf("marked before %v:\n%s", app.LoadingGrace, h.screen())
		}
		h.awaitGrace()
		if !c.marked(h) {
			t.Fatalf("not marked after %v:\n%s", app.LoadingGrace, h.screen())
		}
		if h.contains("Looking up session abc") {
			t.Errorf("a change without a dialog showed its progress report:\n%s", h.screen())
		}
		release()
		h.awaitResult()
		if !c.saved(h) || !c.marked(h) {
			t.Errorf("saved %v, marked %v; the mark stays until the reload after the save arrives", c.saved(h), c.marked(h))
		}
		h.await(func(tea.Msg) bool { return !c.marked(h) })
		if !c.shown(h) {
			t.Errorf("the mark cleared before the screen showed the change:\n%s", h.screen())
		}
	})
	t.Run("refusal", func(t *testing.T) {
		h := newCheckedHarness(t, harnessOpts{})
		c.start(h)
		h.checker.Answer(refusal)
		c.change(h)
		h.awaitAll(is[opResultMsg], is[jobGraceMsg])
		if c.saved(h) || c.shown(h) || c.marked(h) {
			t.Errorf("saved %v, shown %v, marked %v; a refusal saves nothing and leaves no mark:\n%s", c.saved(h), c.shown(h), c.marked(h), h.screen())
		}
		if got := h.notice(); got != refused {
			t.Errorf("notice = %q, want %q", got, refused)
		}
	})
	t.Run("failed check", func(t *testing.T) {
		h := newCheckedHarness(t, harnessOpts{})
		c.start(h)
		h.checker.Answer(failedCheck)
		c.change(h)
		h.awaitResult()
		h.await(func(tea.Msg) bool { return c.shown(h) })
		if !c.saved(h) || c.marked(h) {
			t.Errorf("saved %v, marked %v; a failed check saves the change", c.saved(h), c.marked(h))
		}
		if got := h.notice(); got != unchecked {
			t.Errorf("notice = %q, want %q", got, unchecked)
		}
	})
}

func TestMarks_ARowChangedTwiceStaysMarkedUntilBothChangesSave(t *testing.T) {
	h := newCheckedHarness(t, harnessOpts{})
	first, second := make(chan struct{}), make(chan struct{})
	releaseFirst, releaseSecond := sync.OnceFunc(func() { close(first) }), sync.OnceFunc(func() { close(second) })
	t.Cleanup(releaseFirst)
	t.Cleanup(releaseSecond)
	var calls atomic.Int32
	h.checker.During(func(ctx context.Context) {
		gate := map[int32]chan struct{}{1: first, 2: second}[calls.Add(1)]
		if gate == nil {
			return
		}
		select {
		case <-gate:
		case <-ctx.Done():
		}
	})
	marked := rowMarked("w1")
	h.pressAsync("x")
	h.awaitGrace()
	h.pressAsync("x")
	releaseFirst()
	h.awaitResult()
	h.awaitReloadAfterSave()
	if !marked(h) {
		t.Errorf("the mark cleared while the second change was still saving:\n%s", h.screen())
	}
	releaseSecond()
	h.awaitResult()
	h.awaitReloadAfterSave()
	if marked(h) {
		t.Errorf("the mark stayed after both changes saved:\n%s", h.screen())
	}
	if got := h.item("w1").Status; got != domain.StatusTodo {
		t.Errorf("status = %q; two toggles bring the item back to %q", got, domain.StatusTodo)
	}
}

func TestMarkBoard_AGraceForASaveThatEndedDoesNotShowTheNextSavesMark(t *testing.T) {
	b, k := newMarkBoard(), rowMark(1)
	ended, waiting := newJob(nil), newJob(nil)
	b.add(k, ended)
	b.settle(ended)
	b.add(k, waiting)
	b.grace(k, ended)
	if b.shown(k) {
		t.Error("the mark showed before the waiting save's own grace")
	}
	b.grace(k, waiting)
	if !b.shown(k) {
		t.Error("the mark did not show after the waiting save's grace")
	}
}

func (h *harness) showMark(k markKey) *job {
	j := newJob(nil)
	h.m.ws.marks.add(k, j)
	h.m.ws.marks.grace(k, j)
	h.m.refresh()
	return j
}

func fadedWithDimMark(t *testing.T, th *theme, foregroundAt func(text string) string, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if got, want := foregroundAt(text), foreground(th, th.faint); got != want {
			t.Errorf("%q color = %s, want faint %s", text, got, want)
		}
	}
	if got, want := foregroundAt(pendingGlyph), foreground(th, th.dim); got != want {
		t.Errorf("%s color = %s, want dim %s", pendingGlyph, got, want)
	}
}

func fadedOnAccent(t *testing.T, h *harness, texts ...string) {
	t.Helper()
	th := h.m.th
	for _, text := range append(texts, pendingGlyph) {
		if got, want := h.foregroundAt(text), foreground(th, th.onAccent); got != want || !h.faintAt(text) {
			t.Errorf("%q color = %s, faint %v; want faint %s", text, got, h.faintAt(text), want)
		}
	}
}

func fadedOnCard(t *testing.T, h *harness, texts ...string) {
	t.Helper()
	fadedWithDimMark(t, h.m.th, h.foregroundAt, texts...)
}

func fadedWithoutColor(t *testing.T, h *harness, texts ...string) {
	t.Helper()
	h.send(tea.ColorProfileMsg{Profile: colorprofile.ASCII})
	for _, text := range texts {
		if !h.faintAt(text) {
			t.Errorf("without color %q is not faint", text)
		}
	}
}

func TestMarks_ARowMarkDimsTheRowWithAnEllipsisBeforeItsStatus(t *testing.T) {
	for _, c := range []struct {
		name   string
		item   int64
		status string
		ends   string
		look   func(t *testing.T, h *harness, texts ...string)
	}{
		{"a row", 2, domain.StatusTodo, pendingGlyph + " To do", fadedOnCard},
		{"the selected row", 1, domain.StatusTodo, pendingGlyph + " To do", fadedOnAccent},
		{"a row without color", 2, domain.StatusTodo, pendingGlyph + " To do", fadedWithoutColor},
		{"a row with the widest status", 2, "in-progress", pendingGlyph + " In progress", fadedOnCard},
	} {
		t.Run(c.name, func(t *testing.T) {
			be := newFakeBackend()
			be.seedList("A", "a1", "a2")
			be.items[c.item-1].Status = c.status
			h := newHarnessWith(t, be, harnessOpts{})
			h.showMark(rowMark(c.item))
			if got := strings.TrimSpace(h.rowTextOf(c.item)); !strings.HasSuffix(got, c.ends) {
				t.Errorf("row = %q, want it to end with %q", got, c.ends)
			}
			c.look(t, h, be.items[c.item-1].Title)
		})
	}
}

func TestMarks_ASaveThatReloadsNothingClearsItsMarkAtOnce(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	j := h.showMark(rowMark(1))
	if cmd := h.m.ctl.reloadAfter(reloadPlan{}, j); cmd != nil || h.m.ws.marks.shown(rowMark(1)) {
		t.Errorf("reload %v, mark shown %v; a save with nothing to reload leaves no mark behind", cmd != nil, h.m.ws.marks.shown(rowMark(1)))
	}
}

func TestMarks_AMetadataMarkDimsTheEntryWithAnEllipsisInPlaceOfItsRemoveButton(t *testing.T) {
	be := newFakeBackend()
	be.seedList("A", "a1")
	be.items[0].Meta = domain.Meta{"ticket": "ENG-1"}
	h := newHarnessWith(t, be, harnessOpts{})
	h.keys("z")
	h.showMark(metaMark(1, "ticket"))
	if line := strings.TrimSpace(h.line(h.rowOf("ticket"))); !strings.HasSuffix(line, pendingGlyph) {
		t.Errorf("key line = %q, want it to end with %q", line, pendingGlyph)
	}
	if h.contains(metaRemoveGlyph) || h.hasRegion(hitInspectorMetaRemove, nil) {
		t.Errorf("the %s button is still there:\n%s", metaRemoveGlyph, h.screen())
	}
	fadedOnCard(t, h, "ticket", "ENG-1")
}

func TestMarks_AListMarkDimsTheCardHeaderWithAnEllipsisAfterTheName(t *testing.T) {
	be := newFakeBackend()
	be.seedList("Sprint", "a1")
	be.lists[0].Assignee = "claude"
	h := newHarnessWith(t, be, harnessOpts{})
	h.showMark(listMark(1))
	h.requireText("1 Sprint " + pendingGlyph + " @claude")
	r := h.regionOf(hitCardAssignee, forList(1))
	if got := ansi.Cut(h.line(r.y), r.x, r.x+r.w); got != "@claude" {
		t.Errorf("the assignee's click area covers %q, want %q", got, "@claude")
	}
	header := h.rowOf("@claude")
	onHeader := func(text string) string { return h.foregroundOnRow(header, text) }
	fadedWithDimMark(t, h.m.th, onHeader, headerLightDot, "1 ", "Sprint", "@claude")
}

func TestMarks_AnArchivedListMarkTakesThePlaceOfItsButtons(t *testing.T) {
	be := newFakeBackend()
	be.seedList("Sprint", "a1")
	retro := be.seedList("Q3 retro", "r1")
	be.seedList("Old", "o1")
	be.lists[1].Archived, be.lists[2].Archived = true, true
	h := newHarnessWith(t, be, harnessOpts{})
	h.keys("V")
	h.showMark(listMark(retro.ID))
	column := func(name, text string) int {
		for _, l := range h.dialogLines() {
			if i := strings.Index(l, text); i >= 0 && strings.Contains(l, name) {
				return ansi.StringWidth(l[:i])
			}
		}
		return -1
	}
	if got, want := column("Q3 retro", pendingGlyph), column("Old", "Restore"); got != want || column("Q3 retro", "Restore") >= 0 || column("Q3 retro", "Delete") >= 0 {
		t.Errorf("%s at column %d, want %d in place of the Restore and Delete buttons:\n%s", pendingGlyph, got, want, strings.Join(h.dialogLines(), "\n"))
	}
	fadedOnAccent(t, h, "Q3 retro  ")
	calls := len(be.calls)
	for _, press := range []func(){
		func() { h.keys("enter") },
		func() { h.keys("d") },
		func() { h.clickArchivedModal(0, buttonRestore) },
		func() { h.clickArchivedModal(0, buttonDelete) },
	} {
		press()
		if _, archived := h.m.ov.modals.top().(*archivedModal); !archived {
			t.Fatalf("a list that is still restoring opened another dialog:\n%s", h.screen())
		}
	}
	if got := be.calls[calls:]; slices.ContainsFunc(got, func(c string) bool {
		return strings.HasPrefix(c, "archive-list") || strings.HasPrefix(c, "delete-list")
	}) {
		t.Errorf("a list that is still restoring was changed again: %v", got)
	}
}

func TestMarks_AListMarkKeepsALongNameInsideTheCard(t *testing.T) {
	be := newFakeBackend()
	be.seedList("A list whose name is long enough to fill the whole header", "a1")
	be.seedList("Inbox", "b1")
	h := newHarnessWith(t, be, harnessOpts{width: 100, height: 12})
	h.showMark(listMark(1))
	r := h.regionOf(hitCardHeader, forList(1))
	header := strings.TrimRight(ansi.Cut(h.line(r.y), r.x, r.x+r.w), " ")
	if !strings.HasSuffix(header, " "+pendingGlyph) || ansi.StringWidth(header) > r.w-cardPadX {
		t.Errorf("header = %q, want it to end with %q within %d columns", header, " "+pendingGlyph, r.w-cardPadX)
	}
}
