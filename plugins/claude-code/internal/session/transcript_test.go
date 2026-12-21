package session_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zion-off/blanc/plugins/claude-code/internal/session"
)

func writeTranscript(t *testing.T, projects, project, id string, lines ...string) string {
	t.Helper()
	dir := filepath.Join(projects, project)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, id+".jsonl")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTranscripts_ReadTheFirstWorkingDirectoryTheSessionRecorded(t *testing.T) {
	projects := t.TempDir()
	writeTranscript(t, projects, "-w-app", "abc",
		`{"type":"mode","sessionId":"abc"}`,
		`{"type":"user","cwd":"/w/app","sessionId":"abc"}`,
		`{"type":"user","cwd":"/w/app/sub","sessionId":"abc"}`,
	)
	got, err := session.NewTranscripts(projects, quiet()).Cwd("abc")
	if err != nil || got != "/w/app" {
		t.Errorf("Cwd() = %q, %v", got, err)
	}
}

func TestTranscripts_TheMostRecentTranscriptWinsWhenSeveralProjectsHoldTheSession(t *testing.T) {
	projects := t.TempDir()
	older := writeTranscript(t, projects, "-w-old", "abc", `{"cwd":"/w/old"}`)
	writeTranscript(t, projects, "-w-new", "abc", `{"cwd":"/w/new"}`)
	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(older, past, past); err != nil {
		t.Fatal(err)
	}
	got, err := session.NewTranscripts(projects, quiet()).Cwd("abc")
	if err != nil || got != "/w/new" {
		t.Errorf("Cwd() = %q, %v", got, err)
	}
}

func TestTranscripts_ReportWhenThereIsNothingToReadTheDirectoryFrom(t *testing.T) {
	projects := t.TempDir()
	writeTranscript(t, projects, "-w-app", "empty", `{"type":"mode"}`)
	writeTranscript(t, projects, "-w-app", "other", `{"cwd":"/w/other"}`)
	tests := []struct {
		name, dir, id string
	}{
		{"unknown session", projects, "abc"},
		{"no directory recorded", projects, "empty"},
		{"missing projects directory", filepath.Join(projects, "missing"), "other"},
		{"id that climbs out of the directory", projects, "../-w-app/other"},
		{"empty id", projects, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, err := session.NewTranscripts(tt.dir, quiet()).Cwd(tt.id); !errors.Is(err, session.ErrNoTranscript) {
				t.Errorf("Cwd() = %q, %v", got, err)
			}
		})
	}
}

func TestTranscripts_ACorruptTranscriptIsAnErrorNotAMissingOne(t *testing.T) {
	projects := t.TempDir()
	writeTranscript(t, projects, "-w-app", "abc", `{"type":"mode"}`, `not json`)
	_, err := session.NewTranscripts(projects, quiet()).Cwd("abc")
	if err == nil || errors.Is(err, session.ErrNoTranscript) {
		t.Errorf("error = %v", err)
	}
}

func TestTranscripts_FindASessionInASymlinkedProjectDirectory(t *testing.T) {
	projects, elsewhere := t.TempDir(), t.TempDir()
	writeTranscript(t, elsewhere, "real", "abc", `{"cwd":"/w/app"}`)
	if err := os.Symlink(filepath.Join(elsewhere, "real"), filepath.Join(projects, "-w-app")); err != nil {
		t.Fatal(err)
	}
	got, err := session.NewTranscripts(projects, quiet()).Cwd("abc")
	if err != nil || got != "/w/app" {
		t.Errorf("Cwd() = %q, %v", got, err)
	}
}
