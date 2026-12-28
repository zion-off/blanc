package uistate

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"

	"github.com/zion-off/blanc/internal/atomicfile"
)

type File struct {
	path string
}

type state struct {
	InspectorWidth  int  `json:"inspector_width,omitempty"`
	InspectorHidden bool `json:"inspector_hidden,omitempty"`
	BoardOpen       bool `json:"board_open,omitempty"`
	// AutoHideOff holds the lists whose auto-hide switch is off, ordered
	// by id. Every other list has it on.
	AutoHideOff []int64 `json:"auto_hide_off,omitempty"`
	// HiddenStatuses holds the statuses whose column of the board is
	// hidden, ordered by key.
	HiddenStatuses []string `json:"hidden_statuses,omitempty"`
}

func NewFile(path string) *File { return &File{path: path} }

func (f *File) InspectorWidth() (int, error) {
	st, err := f.load()
	if err != nil {
		return 0, err
	}
	return max(st.InspectorWidth, 0), nil
}

func (f *File) SetInspectorWidth(width int) error {
	return f.update(func(st *state) { st.InspectorWidth = width })
}

func (f *File) InspectorHidden() (bool, error) {
	st, err := f.load()
	return st.InspectorHidden, err
}

func (f *File) SetInspectorHidden(hidden bool) error {
	return f.update(func(st *state) { st.InspectorHidden = hidden })
}

func (f *File) BoardOpen() (bool, error) {
	st, err := f.load()
	return st.BoardOpen, err
}

func (f *File) SetBoardOpen(open bool) error {
	return f.update(func(st *state) { st.BoardOpen = open })
}

// AutoHideOff returns the lists whose auto-hide switch is off.
func (f *File) AutoHideOff() ([]int64, error) {
	st, err := f.load()
	if err != nil {
		return nil, err
	}
	return st.AutoHideOff, nil
}

// SetAutoHide turns the auto-hide switch of a list on or off.
func (f *File) SetAutoHide(listID int64, on bool) error {
	return f.update(func(st *state) {
		i, found := slices.BinarySearch(st.AutoHideOff, listID)
		switch {
		case on && found:
			st.AutoHideOff = slices.Delete(st.AutoHideOff, i, i+1)
		case !on && !found:
			st.AutoHideOff = slices.Insert(st.AutoHideOff, i, listID)
		}
	})
}

// HiddenStatuses returns the statuses whose column of the board is hidden.
func (f *File) HiddenStatuses() ([]string, error) {
	st, err := f.load()
	if err != nil {
		return nil, err
	}
	return st.HiddenStatuses, nil
}

// SetStatusesHidden hides or shows the columns of statuses.
func (f *File) SetStatusesHidden(keys []string, hidden bool) error {
	return f.update(func(st *state) {
		for _, key := range keys {
			i, found := slices.BinarySearch(st.HiddenStatuses, key)
			switch {
			case !hidden && found:
				st.HiddenStatuses = slices.Delete(st.HiddenStatuses, i, i+1)
			case hidden && !found:
				st.HiddenStatuses = slices.Insert(st.HiddenStatuses, i, key)
			}
		}
	})
}

// update changes the state in the file. A file that cannot be read is
// replaced.
func (f *File) update(change func(*state)) error {
	st, err := f.load()
	if err != nil {
		st = state{}
	}
	change(&st)
	return f.save(st)
}

func (f *File) load() (state, error) {
	data, err := os.ReadFile(f.path)
	if errors.Is(err, fs.ErrNotExist) {
		return state{}, nil
	}
	if err != nil {
		return state{}, fmt.Errorf("read %s: %w", f.path, err)
	}
	var st state
	if err := json.Unmarshal(data, &st); err != nil {
		return state{}, fmt.Errorf("read %s: %w; the next change replaces the file", f.path, err)
	}
	slices.Sort(st.AutoHideOff)
	st.AutoHideOff = slices.Compact(st.AutoHideOff)
	slices.Sort(st.HiddenStatuses)
	st.HiddenStatuses = slices.Compact(st.HiddenStatuses)
	return st, nil
}

func (f *File) save(st state) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.Write(f.path, append(data, '\n'), atomicfile.Private)
}
