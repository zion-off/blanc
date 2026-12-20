package plugindist

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"

	"github.com/zion-off/blanc/internal/atomicfile"
)

type Origins struct {
	path string
}

func NewOrigins(path string) *Origins { return &Origins{path: path} }

func (o *Origins) Load() (map[string]string, error) {
	data, err := os.ReadFile(o.path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", o.path, err)
	}
	origins := map[string]string{}
	if err := json.Unmarshal(data, &origins); err != nil {
		return nil, fmt.Errorf("read %s: %w; delete the file to forget where plugins came from", o.path, err)
	}
	return origins, nil
}

func (o *Origins) Set(name, repo string) error {
	origins, err := o.Load()
	if err != nil {
		return err
	}
	if repo == "" {
		if _, known := origins[name]; !known {
			return nil
		}
		delete(origins, name)
	} else {
		if origins[name] == repo {
			return nil
		}
		origins[name] = repo
	}
	return o.save(origins)
}

func (o *Origins) save(origins map[string]string) error {
	data, err := json.MarshalIndent(maps.Clone(origins), "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.Write(o.path, append(data, '\n'), atomicfile.Private)
}
