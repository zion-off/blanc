package bootstrap

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStoreIdentityLeavesSecretsOut(t *testing.T) {
	withToken := newStoreIdentity("d1", map[string]string{"url": "https://example.test", "token": "s3cret", "api_key": "k"})
	withOtherToken := newStoreIdentity("d1", map[string]string{"url": "https://example.test", "token": "other"})
	if withToken.key() != withOtherToken.key() {
		t.Fatalf("a secret option changed the identity: %v vs %v", withToken, withOtherToken)
	}
	if _, ok := withToken.Options["token"]; ok {
		t.Fatalf("identity kept a secret option: %v", withToken.Options)
	}
}

func TestStoreIdentityTellsStoresApart(t *testing.T) {
	keys := map[string]string{}
	for name, id := range map[string]storeIdentity{
		"sqlite a":  newStoreIdentity("sqlite", map[string]string{"path": "/data/a.db"}),
		"sqlite b":  newStoreIdentity("sqlite", map[string]string{"path": "/data/b.db"}),
		"d1":        newStoreIdentity("d1", map[string]string{"path": "/data/a.db"}),
		"no option": newStoreIdentity("sqlite", nil),
	} {
		key := id.key()
		if other, ok := keys[key]; ok {
			t.Fatalf("%s and %s share the key %s", name, other, key)
		}
		keys[key] = name
	}
}

func TestStoreIdentityResolvesARelativePath(t *testing.T) {
	abs, err := filepath.Abs("blanc.db")
	if err != nil {
		t.Fatal(err)
	}
	relative := newStoreIdentity("sqlite", map[string]string{"path": "blanc.db"})
	absolute := newStoreIdentity("sqlite", map[string]string{"path": abs})
	if relative.key() != absolute.key() {
		t.Fatalf("relative %v and absolute %v paths name different stores", relative, absolute)
	}
}

func TestSweepLogFileRoundTrips(t *testing.T) {
	dir := t.TempDir()
	log := newSweepLogFile(dir, newStoreIdentity("d1", map[string]string{"url": "https://example.test", "token": "s3cret"}))
	if last, err := log.LastSweep(); err != nil || !last.IsZero() {
		t.Fatalf("LastSweep before any sweep = %v, %v; want the zero time", last, err)
	}
	at := time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)
	if err := log.RecordSweep(at); err != nil {
		t.Fatal(err)
	}
	last, err := log.LastSweep()
	if err != nil || !last.Equal(at) {
		t.Fatalf("LastSweep = %v, %v; want %v", last, err, at)
	}
	if !strings.HasPrefix(log.path, filepath.Join(dir, sweepLogDir)+string(filepath.Separator)) {
		t.Fatalf("log file %s is not in the state directory %s", log.path, dir)
	}
	data, err := os.ReadFile(log.path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "s3cret") || strings.Contains(log.path, "s3cret") {
		t.Fatalf("the sweep log holds a secret: %s: %s", log.path, data)
	}
}

func TestSweepLogFileReportsACorruptFile(t *testing.T) {
	log := newSweepLogFile(t.TempDir(), newStoreIdentity("sqlite", nil))
	if err := os.MkdirAll(filepath.Dir(log.path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(log.path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := log.LastSweep(); err == nil {
		t.Fatal("LastSweep of a corrupt file succeeded")
	}
	at := time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)
	if err := log.RecordSweep(at); err != nil {
		t.Fatal(err)
	}
	if last, err := log.LastSweep(); err != nil || !last.Equal(at) {
		t.Fatalf("after a sweep LastSweep = %v, %v; want %v", last, err, at)
	}
}

func TestSweepLogFileRemovesTheLogsOfStoresNotSweptForAMonth(t *testing.T) {
	dir := t.TempDir()
	at := time.Now().UTC()
	stale := newSweepLogFile(dir, newStoreIdentity("sqlite", map[string]string{"path": "/tmp/gone.db"}))
	recent := newSweepLogFile(dir, newStoreIdentity("sqlite", map[string]string{"path": "/tmp/kept.db"}))
	for log, sweptAt := range map[sweepLogFile]time.Time{stale: at.Add(-staleSweepLog - time.Hour), recent: at.Add(-staleSweepLog + time.Hour)} {
		if err := log.RecordSweep(sweptAt); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(log.path, sweptAt, sweptAt); err != nil {
			t.Fatal(err)
		}
	}
	current := newSweepLogFile(dir, newStoreIdentity("sqlite", nil))
	if err := current.RecordSweep(at); err != nil {
		t.Fatal(err)
	}
	for log, want := range map[sweepLogFile]bool{stale: false, recent: true, current: true} {
		if _, err := os.Stat(log.path); (err == nil) != want {
			t.Errorf("%s exists = %v, want %v", log.path, err == nil, want)
		}
	}
}
