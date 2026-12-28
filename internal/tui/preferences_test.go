package tui

import (
	"errors"
	"slices"
	"testing"
)

type fakePrefs struct {
	width    int
	loadErr  error
	saveErr  error
	attempts []int
	off      []int64
	hidden   bool
	board    bool
}

func (f *fakePrefs) InspectorHidden() (bool, error) { return f.hidden, f.loadErr }

func (f *fakePrefs) SetInspectorHidden(hidden bool) error {
	if f.saveErr == nil {
		f.hidden = hidden
	}
	return f.saveErr
}

func (f *fakePrefs) BoardOpen() (bool, error) { return f.board, f.loadErr }

func (f *fakePrefs) SetBoardOpen(open bool) error {
	if f.saveErr == nil {
		f.board = open
	}
	return f.saveErr
}

func (f *fakePrefs) InspectorWidth() (int, error) { return f.width, f.loadErr }

func (f *fakePrefs) SetInspectorWidth(width int) error {
	f.attempts = append(f.attempts, width)
	if f.saveErr == nil {
		f.width = width
	}
	return f.saveErr
}

func (f *fakePrefs) AutoHideOff() ([]int64, error) { return slices.Clone(f.off), f.loadErr }

func (f *fakePrefs) SetAutoHide(id int64, on bool) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	f.off = slices.DeleteFunc(f.off, func(x int64) bool { return x == id })
	if !on {
		f.off = append(f.off, id)
	}
	return nil
}

func maximizedWith(t *testing.T, prefs Preferences) *harness {
	t.Helper()
	h := newHarnessWith(t, threeLists(), harnessOpts{prefs: prefs})
	h.keys("z")
	return h
}

func resizeInspectorBy(h *harness, columns int) {
	h.t.Helper()
	d := h.regionOf(hitInspectorDivider, nil)
	h.press(d.x, d.y+3)
	h.drag(d.x-columns, d.y+3)
	h.release(d.x-columns, d.y+3)
}

func TestInspectorWidth_IsRestoredFromThePreferences(t *testing.T) {
	h := maximizedWith(t, &fakePrefs{width: inspectorWide + 12})
	if got := h.inspectorWidth(); got != inspectorWide+12 {
		t.Fatalf("width = %d, want the saved %d", got, inspectorWide+12)
	}
}

func TestInspectorWidth_IsSavedWhenTheResizeEnds(t *testing.T) {
	prefs := &fakePrefs{}
	h := maximizedWith(t, prefs)
	d := h.regionOf(hitInspectorDivider, nil)
	h.press(d.x, d.y+3)
	h.drag(d.x-10, d.y+3)
	if len(prefs.attempts) != 0 {
		t.Fatalf("saved %v while the divider was still being dragged", prefs.attempts)
	}
	h.release(d.x-10, d.y+3)
	if want := []int{inspectorWide + 10}; !slices.Equal(prefs.attempts, want) {
		t.Fatalf("saved %v, want %v", prefs.attempts, want)
	}
}

func TestInspectorWidth_IsNotSavedWhenTheResizeEndsWhereItStarted(t *testing.T) {
	prefs := &fakePrefs{width: inspectorWide + 12}
	h := maximizedWith(t, prefs)
	d := h.regionOf(hitInspectorDivider, nil)
	h.press(d.x, d.y+3)
	h.drag(d.x-5, d.y+3)
	h.drag(d.x, d.y+3)
	h.release(d.x, d.y+3)
	if len(prefs.attempts) != 0 {
		t.Fatalf("saved %v for a resize that changed nothing", prefs.attempts)
	}
}

func TestInspectorWidth_AFailedRestoreFallsBackToTheDefaultAndTheNextResizeSaves(t *testing.T) {
	prefs := &fakePrefs{width: 90, loadErr: errors.New("damaged")}
	h := maximizedWith(t, prefs)
	if got := h.inspectorWidth(); got != inspectorWide {
		t.Fatalf("width = %d, want the default %d", got, inspectorWide)
	}
	resizeInspectorBy(h, 6)
	if want := []int{inspectorWide + 6}; !slices.Equal(prefs.attempts, want) {
		t.Fatalf("saved %v, want %v", prefs.attempts, want)
	}
}

func TestInspectorWidth_AFailedSaveKeepsTheNewWidthAndIsRetriedByTheNextResize(t *testing.T) {
	prefs := &fakePrefs{saveErr: errors.New("read-only")}
	h := maximizedWith(t, prefs)
	resizeInspectorBy(h, 8)
	if got := h.inspectorWidth(); got != inspectorWide+8 {
		t.Fatalf("width = %d after a failed save, want %d", got, inspectorWide+8)
	}
	prefs.saveErr = nil
	resizeInspectorBy(h, 4)
	if want := []int{inspectorWide + 8, inspectorWide + 12}; !slices.Equal(prefs.attempts, want) {
		t.Fatalf("attempts %v, want %v", prefs.attempts, want)
	}
	if prefs.width != inspectorWide+12 {
		t.Fatalf("saved width = %d, want %d", prefs.width, inspectorWide+12)
	}
}

func (f *fakePrefs) HiddenStatuses() ([]string, error) { return nil, nil }

func (f *fakePrefs) SetStatusesHidden([]string, bool) error { return nil }
