package bootstrap

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/zion-off/blanc/internal/atomicfile"
)

const sweepLogDir = "sweeps"

// storeIdentity names one store: its backend and the options that are not
// secret, with a relative path made absolute, so the same store has the
// same identity from any directory and no secret is part of it.
type storeIdentity struct {
	Backend string            `json:"backend"`
	Options map[string]string `json:"options"`
}

func newStoreIdentity(backend string, options map[string]string) storeIdentity {
	public := make(map[string]string, len(options))
	for key, value := range options {
		if !SecretOption(key) {
			public[key] = storeOptionValue(key, value)
		}
	}
	return storeIdentity{Backend: backend, Options: public}
}

// key is a file name for the identity. It is a digest, so options such as
// a database address do not show up in a directory listing.
func (id storeIdentity) key() string {
	data, _ := json.Marshal(id) // a struct of strings always encodes; map keys are sorted
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:16])
}

// storeOptionValue returns the value a store option means: a relative path
// is relative to the directory blanc runs in.
func storeOptionValue(key, value string) string {
	if key != storePathOption || value == "" {
		return value
	}
	if abs, err := filepath.Abs(value); err == nil {
		return abs
	}
	return value
}

const storePathOption = "path"

// sweepLogFile is the app.SweepLog of one store on this machine: a small
// JSON file in blanc's state directory, named by the store's identity.
type sweepLogFile struct {
	path string
}

type sweepRecord struct {
	SweptAt time.Time `json:"swept_at"`
}

func newSweepLogFile(stateDir string, id storeIdentity) sweepLogFile {
	return sweepLogFile{path: filepath.Join(stateDir, sweepLogDir, id.key()+".json")}
}

func (f sweepLogFile) LastSweep() (time.Time, error) {
	data, err := os.ReadFile(f.path)
	if errors.Is(err, fs.ErrNotExist) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("read %s: %w", f.path, err)
	}
	var rec sweepRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return time.Time{}, fmt.Errorf("read %s: %w; the next sweep replaces the file", f.path, err)
	}
	return rec.SweptAt, nil
}

func (f sweepLogFile) RecordSweep(at time.Time) error {
	data, err := json.Marshal(sweepRecord{SweptAt: at.UTC()})
	if err != nil {
		return err
	}
	return atomicfile.Write(f.path, append(data, '\n'), atomicfile.Private)
}
