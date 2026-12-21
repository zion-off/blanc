package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"time"
)

const (
	transcriptSuffix    = ".jsonl"
	transcriptScanLimit = 200
)

var ErrNoTranscript = errors.New("no transcript of the session")

type Transcripts struct {
	dir string
	log *slog.Logger
}

func NewTranscripts(dir string, log *slog.Logger) *Transcripts {
	return &Transcripts{dir: dir, log: log}
}

func (t *Transcripts) Cwd(id string) (string, error) {
	if id == "" || filepath.Base(id) != id || id == ".." {
		return "", fmt.Errorf("session id %q: %w", id, ErrNoTranscript)
	}
	path, err := t.newest(id)
	if err != nil {
		return "", err
	}
	cwd, err := firstCwd(path)
	if err != nil {
		return "", fmt.Errorf("read transcript %s: %w", path, err)
	}
	if cwd == "" {
		return "", fmt.Errorf("transcript %s records no working directory: %w", path, ErrNoTranscript)
	}
	t.log.Debug("working directory read from the transcript", "session", id, "path", path, "cwd", cwd)
	return cwd, nil
}

func (t *Transcripts) newest(id string) (string, error) {
	projects, err := os.ReadDir(t.dir)
	if errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("transcript directory %s: %w", t.dir, ErrNoTranscript)
	}
	if err != nil {
		return "", fmt.Errorf("read transcript directory %s: %w", t.dir, err)
	}
	var best string
	var bestTime time.Time
	for _, project := range projects {
		path := filepath.Join(t.dir, project.Name(), id+transcriptSuffix)
		info, err := os.Stat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("stat transcript %s: %w", path, err)
		}
		if best == "" || info.ModTime().After(bestTime) {
			best, bestTime = path, info.ModTime()
		}
	}
	if best == "" {
		return "", fmt.Errorf("session %s in %s: %w", id, t.dir, ErrNoTranscript)
	}
	return best, nil
}

func firstCwd(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	for range transcriptScanLimit {
		var record struct {
			Cwd string `json:"cwd"`
		}
		if err := decoder.Decode(&record); err != nil {
			if errors.Is(err, io.EOF) {
				return "", nil
			}
			return "", err
		}
		if record.Cwd != "" {
			return record.Cwd, nil
		}
	}
	return "", nil
}
