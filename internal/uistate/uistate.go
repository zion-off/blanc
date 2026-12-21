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
	InspectorWidth int `json:"inspector_width,omitempty"`
	// AutoHideOff holds the lists whose auto-hide switch is off, ordered
	// by id. Every other list has it on.
	AutoHideOff []int64 `json:"auto_hide_off,omitempty"`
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
	return st, nil
}

func (f *File) save(st state) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.Write(f.path, append(data, '\n'), atomicfile.Private)
}
