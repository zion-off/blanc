package tui

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/zion-off/blanc/internal/uistate"
)

func restarted(t *testing.T, prefs Preferences, view ViewSpec) *harness {
	t.Helper()
	return newHarnessWith(t, threeLists(), harnessOpts{inspector: true, width: 200, height: 50, prefs: prefs, view: view})
}

func TestLayout_InspectorAndBoardSurviveARestart(t *testing.T) {
	prefs := uistate.NewFile(filepath.Join(t.TempDir(), "state.json"))
	first := restarted(t, prefs, ViewSpec{})
	first.keys("t", "f")

	second := restarted(t, prefs, ViewSpec{})
	if second.m.ws.board == nil || !second.m.ws.inspectorHidden {
		t.Fatalf("board = %v, inspector hidden = %v; want the board with the inspector closed", second.m.ws.board != nil, second.m.ws.inspectorHidden)
	}
	second.keys("t", "f")

	third := restarted(t, prefs, ViewSpec{})
	if third.m.ws.board != nil || third.m.ws.inspectorHidden {
		t.Fatalf("board = %v, inspector hidden = %v; want the grid with the inspector open", third.m.ws.board != nil, third.m.ws.inspectorHidden)
	}
}

func TestLayout_AMaximizedListStartsOnTheGridAndKeepsTheSavedBoard(t *testing.T) {
	prefs := &fakePrefs{board: true}
	h := restarted(t, prefs, ViewSpec{Maximized: "Home"})
	if h.m.ws.board != nil || h.m.ws.maxed == noCard {
		t.Fatalf("board = %v, maximized = %v; want the maximized list", h.m.ws.board != nil, h.m.ws.maxed)
	}
	if !prefs.board {
		t.Fatal("the saved layout was overwritten")
	}
}

func TestLayout_UnreadablePreferencesStartOnTheGridWithTheInspector(t *testing.T) {
	h := restarted(t, &fakePrefs{board: true, hidden: true, loadErr: errors.New("unreadable")}, ViewSpec{})
	if h.m.ws.board != nil || h.m.ws.inspectorHidden {
		t.Fatalf("board = %v, inspector hidden = %v; want the defaults", h.m.ws.board != nil, h.m.ws.inspectorHidden)
	}
}

func TestLayout_RestoringTheBoardClosesTheNewListField(t *testing.T) {
	prefs := &fakePrefs{}
	h := restarted(t, prefs, ViewSpec{})
	h.keys("n")
	if !h.m.ov.field.active {
		t.Fatal("the new list field did not open")
	}
	prefs.board = true
	h.m.ctl.restoreBoard(0)
	if h.m.ws.board == nil || h.m.ov.field.active {
		t.Fatalf("board = %v, field active = %v; want the board without the field", h.m.ws.board != nil, h.m.ov.field.active)
	}
}
