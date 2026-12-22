package verb_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/zion-off/blanc/plugins/claude-code/internal/session"
	"github.com/zion-off/blanc/plugins/claude-code/internal/verb"
)

type fakeLineage struct {
	descends bool
	err      error
}

func (f fakeLineage) Descends(context.Context, int, int) (bool, error) { return f.descends, f.err }

type fakeProcessSessions struct {
	id  string
	err error
}

func (f fakeProcessSessions) ByPID(int) (session.Session, error) {
	return session.Session{ID: f.id}, f.err
}

func TestIdentify(t *testing.T) {
	claude := map[string]string{"CLAUDE_CODE_SESSION_ID": "abc", "CLAUDE_PID": "200"}
	descends, registered := fakeLineage{descends: true}, fakeProcessSessions{id: "abc"}
	for name, tc := range map[string]struct {
		env      map[string]string
		lineage  fakeLineage
		sessions fakeProcessSessions
		want     string
		fails    bool
	}{
		"a session":         {env: claude, lineage: descends, sessions: registered, want: `{"id":"abc"}`},
		"not claude":        {lineage: descends, sessions: registered},
		"inherited":         {env: claude, sessions: registered},
		"another session":   {env: claude, lineage: descends, sessions: fakeProcessSessions{id: "def"}},
		"no ancestry":       {env: claude, lineage: fakeLineage{err: errors.New("no ps")}, sessions: registered, fails: true},
		"no registry entry": {env: claude, lineage: descends, sessions: fakeProcessSessions{err: session.ErrNotFound}, fails: true},
		"a bad process id":  {env: map[string]string{"CLAUDE_CODE_SESSION_ID": "abc", "CLAUDE_PID": "x"}, fails: true},
	} {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			getenv := func(key string) string { return tc.env[key] }
			err := verb.NewIdentify(getenv, 300, tc.lineage, tc.sessions, quiet()).Run(context.Background(), nil, strings.NewReader("{}"), &out)
			if (err != nil) != tc.fails || strings.TrimSpace(out.String()) != tc.want {
				t.Errorf("output = %q, error = %v", out.String(), err)
			}
		})
	}
}
