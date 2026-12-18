package tui

import (
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/domain"
)

func TestValidateListName(t *testing.T) {
	active := []domain.ListSummary{{List: domain.List{ID: 1, Name: "Work"}}}
	archived := []domain.ListSummary{{List: domain.List{ID: 2, Name: "Garden", Archived: true}}}
	cases := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{"plain", "Home", false},
		{"empty", "", true},
		{"blank", "   ", true},
		{"only digits", "2024", true},
		{"digits with text", "2024 goals", false},
		{"duplicate", "Work", true},
		{"duplicate ignoring case", "wORK", true},
		{"duplicate with padding", "  work ", true},
		{"archived duplicate", "garden", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateListName(tc.input, active, archived)
			if (err != nil) != tc.wantErr {
				t.Fatalf("validateListName(%q) error = %v, wantErr %v", tc.input, err, tc.wantErr)
			}
		})
	}
}

func TestNewList_ChipOpensTheInlineField(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.clickRegion(hitNewList, nil)
	if !h.m.ov.field.active {
		t.Fatal("field not active after clicking the new list chip")
	}
	if strings.Contains(h.line(0), "New list") {
		t.Fatalf("the chip label must give way to the field: %q", h.line(0))
	}
}

func TestNewList_KeyOpensTheFieldAndEnterCreates(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("n")
	h.typeText("Garden")
	h.requireText("Garden")
	h.keys("enter")
	if h.m.ov.field.active {
		t.Fatal("field must close after a successful create")
	}
	if len(be.lists) != 4 || be.lists[3].Name != "Garden" {
		t.Fatalf("lists = %+v", be.lists)
	}
}

func TestNewList_NewListBecomesTheFocusedEmptyCard(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("n")
	h.typeText("Garden")
	h.keys("enter")
	h.send(changeMsg{change: domain.Change{Entity: domain.EntityList, Op: domain.OpCreated, ListID: 4}})
	if h.m.ws.focus != 4 {
		t.Fatalf("focus = %d, want the new list 4", h.m.ws.focus)
	}
	h.requireText("4 Garden")
	h.requireText("No items yet")
}

func TestNewList_EscapeCancelsWithoutCreating(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("n")
	h.typeText("Nope")
	h.keys("esc")
	if h.m.ov.field.active || len(be.lists) != 3 {
		t.Fatalf("active=%v lists=%d", h.m.ov.field.active, len(be.lists))
	}
	h.requireText("New list")
}

func TestNewList_InvalidNamesKeepTheFieldOpenAndExplain(t *testing.T) {
	cases := []struct{ name, text, message string }{
		{"empty", "", "empty"},
		{"digits", "123", "digits"},
		{"duplicate", "work", "exists"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			be := threeLists()
			h := newHarness(t, be, nil)
			h.keys("n")
			h.typeText(tc.text)
			h.keys("enter")
			if !h.m.ov.field.active {
				t.Fatal("a bad name must keep the field open")
			}
			if len(be.lists) != 3 {
				t.Fatalf("lists created despite a bad name: %d", len(be.lists))
			}
			if !strings.Contains(strings.ToLower(h.screen()), tc.message) {
				t.Fatalf("no message containing %q:\n%s", tc.message, h.screen())
			}
		})
	}
}

func TestNewList_FieldReceivesTypingNotShortcuts(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("n")
	h.typeText("xzcq")
	if h.m.ws.maxed != 0 || len(h.m.ws.shown) != 3 {
		t.Fatalf("shortcut keys leaked while typing: maxed=%d shown=%v", h.m.ws.maxed, h.m.ws.shown)
	}
	if got := h.m.ov.field.value(); got != "xzcq" {
		t.Fatalf("field = %q", got)
	}
}

func TestNewList_ClickingElsewhereClosesAnEmptyField(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("n")
	h.click(60, 10)
	if h.m.ov.field.active {
		t.Fatal("an empty field must close on an outside click")
	}
}

func TestNewList_WhileMaximizedReturnsToTheGrid(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("z", "n")
	if h.m.ws.maxed != 0 || !h.m.ov.field.active {
		t.Fatalf("maxed=%d active=%v", h.m.ws.maxed, h.m.ov.field.active)
	}
}

func TestNewList_FailedCreateReportsTheError(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	be.failWith = domain.Invalid("backend refused")
	h.keys("n")
	h.typeText("Garden")
	h.keys("enter")
	h.requireText("backend refused")
}

func TestNewList_RejectsTheNameOfAnArchivedList(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("Z")
	h.keys("n")
	h.typeText("work")
	h.keys("enter")
	if !h.m.ov.field.active {
		t.Fatal("a name taken by an archived list must keep the field open")
	}
	for _, call := range be.calls {
		if strings.HasPrefix(call, "create-list") {
			t.Fatalf("the store was asked to create a duplicate list: %v", be.calls)
		}
	}
	if !strings.Contains(h.screen(), `archived list "Work" already exists`) {
		t.Fatalf("the rejection must name the archived list:\n%s", h.screen())
	}
}
