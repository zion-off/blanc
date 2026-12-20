package atomicfile

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

type Perm struct {
	Dir  fs.FileMode
	File fs.FileMode
}

var Private = Perm{Dir: 0o700, File: 0o600}

func Write(path string, data []byte, perm Perm) error {
	return WriteFrom(path, perm, func(w io.Writer) error {
		_, err := bytes.NewReader(data).WriteTo(w)
		return err
	})
}

func WriteFrom(path string, perm Perm, fill func(io.Writer) error) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, perm.Dir); err != nil {
		return err
	}
	staged, err := os.CreateTemp(dir, "."+filepath.Base(path)+".")
	if err != nil {
		return err
	}
	defer os.Remove(staged.Name())
	if err := finish(staged, perm.File, fill); err != nil {
		return err
	}
	return os.Rename(staged.Name(), path)
}

func finish(staged *os.File, mode fs.FileMode, fill func(io.Writer) error) error {
	err := fill(staged)
	if err == nil {
		err = staged.Chmod(mode)
	}
	if err == nil {
		err = staged.Sync()
	}
	if closeErr := staged.Close(); err == nil {
		err = closeErr
	}
	return err
}
