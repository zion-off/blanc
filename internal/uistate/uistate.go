package uistate

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/zion-off/blanc/internal/atomicfile"
)

type File struct {
	path string
}

type state struct {
	InspectorWidth int `json:"inspector_width,omitempty"`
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
	st, err := f.load()
	if err != nil {
		st = state{}
	}
	st.InspectorWidth = width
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
		return state{}, fmt.Errorf("read %s: %w; the next resize replaces the file", f.path, err)
	}
	return st, nil
}

func (f *File) save(st state) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.Write(f.path, append(data, '\n'), atomicfile.Private)
}
