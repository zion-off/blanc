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
	"github.com/zion-off/blanc/internal/config"
)

const sweepLogDir = "sweeps"

// staleSweepLog is how long the sweep log of a store that is no longer
// opened is kept. Removing it costs at most one extra sweep if the store
// is opened again.
const staleSweepLog = 30 * 24 * time.Hour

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
		if !config.SecretOption(key) {
			public[key] = config.StoreOptionValue(key, value)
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
	if err := atomicfile.Write(f.path, append(data, '\n'), atomicfile.Private); err != nil {
		return err
	}
	f.pruneStale(at)
	return nil
}

// pruneStale removes the sweep logs of the stores no sweep has been
// recorded for within staleSweepLog before at, such as scratch databases
// that no longer exist. It does its best and reports nothing.
func (f sweepLogFile) pruneStale(at time.Time) {
	dir := filepath.Dir(f.path)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		if info, err := entry.Info(); err == nil && at.Sub(info.ModTime()) > staleSweepLog {
			_ = os.Remove(filepath.Join(dir, entry.Name()))
		}
	}
}
