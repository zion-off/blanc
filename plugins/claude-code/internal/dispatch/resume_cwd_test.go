package dispatch_test

import (
	"context"
	"errors"
	"testing"

	"github.com/zion-off/blanc/plugins/claude-code/internal/dispatch"
	"github.com/zion-off/blanc/plugins/claude-code/internal/protocol"
	"github.com/zion-off/blanc/plugins/claude-code/internal/session"
)

type fakeTranscripts struct {
	cwd string
	err error
}

func (f fakeTranscripts) Cwd(string) (string, error) { return f.cwd, f.err }

type fakeRecordDirectory struct {
	dir string
	err error
}

func (f fakeRecordDirectory) ForRecord(context.Context, protocol.Kind, protocol.Record) (string, error) {
	return f.dir, f.err
}

func exists(dirs ...string) func(string) bool {
	return func(path string) bool {
		for _, dir := range dirs {
			if dir == path {
				return true
			}
		}
		return false
	}
}

func itemSubject() protocol.Subject {
	return protocol.Subject{Kind: "item", Item: &protocol.Record{ID: 12, ListID: 3}}
}

func resumeDirectory(transcripts fakeTranscripts, fallback fakeRecordDirectory, isDir func(string) bool) dispatch.ResumeDirectory {
	return dispatch.NewResumeDirectory(transcripts, fallback, isDir, quiet())
}

func TestResumeDirectory_PrefersTheDirectoryTheTranscriptRecorded(t *testing.T) {
	dirs := resumeDirectory(fakeTranscripts{cwd: "/w/app"}, fakeRecordDirectory{dir: "/w/list"}, exists("/w/app", "/w/list"))
	got, err := dirs.ForSession(context.Background(), "abc", itemSubject())
	if err != nil || got != "/w/app" {
		t.Errorf("ForSession() = %q, %v", got, err)
	}
}

func TestResumeDirectory_FallsBackToTheConfiguredDirectoryWhenTheTranscriptCannotHelp(t *testing.T) {
	tests := []struct {
		name        string
		transcripts fakeTranscripts
		isDir       func(string) bool
	}{
		{"no transcript", fakeTranscripts{err: session.ErrNoTranscript}, exists("/w/list")},
		{"unreadable transcript", fakeTranscripts{err: errors.New("permission denied")}, exists("/w/list")},
		{"directory removed since", fakeTranscripts{cwd: "/w/gone"}, exists("/w/list")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := resumeDirectory(tt.transcripts, fakeRecordDirectory{dir: "/w/list"}, tt.isDir).ForSession(context.Background(), "abc", itemSubject())
			if err != nil || got != "/w/list" {
				t.Errorf("ForSession() = %q, %v", got, err)
			}
		})
	}
}

func TestResumeDirectory_WithNoDirectoryAnywhereItReportsWhyTheConfigurationFailed(t *testing.T) {
	failure := errors.New("no working directory")
	dirs := resumeDirectory(fakeTranscripts{err: session.ErrNoTranscript}, fakeRecordDirectory{err: failure}, exists())
	if _, err := dirs.ForSession(context.Background(), "abc", itemSubject()); !errors.Is(err, failure) {
		t.Errorf("error = %v", err)
	}
}

func TestResumeDirectory_ASubjectWithoutARecordIsAnError(t *testing.T) {
	dirs := resumeDirectory(fakeTranscripts{err: session.ErrNoTranscript}, fakeRecordDirectory{dir: "/w/list"}, exists("/w/list"))
	if _, err := dirs.ForSession(context.Background(), "abc", protocol.Subject{Kind: "item"}); err == nil {
		t.Error("expected an error")
	}
}
