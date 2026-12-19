package session

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const registryDirName = "sessions"

type Registry struct {
	dir   string
	probe Prober
	log   *slog.Logger
}

func NewRegistry(dir string, probe Prober, log *slog.Logger) *Registry {
	return &Registry{dir: dir, probe: probe, log: log}
}

func RegistryDir(configDir string, getenv func(string) string, home func() (string, error)) (string, error) {
	base := configDir
	if base == "" {
		base = getenv("CLAUDE_CONFIG_DIR")
	}
	if base == "" {
		userHome, err := home()
		if err != nil {
			return "", fmt.Errorf("locate the home directory: %w", err)
		}
		base = filepath.Join(userHome, ".claude")
	}
	return filepath.Join(base, registryDirName), nil
}

type entry struct {
	SessionID  string `json:"sessionId"`
	PID        int    `json:"pid"`
	Name       string `json:"name"`
	Cwd        string `json:"cwd"`
	Kind       string `json:"kind"`
	Status     string `json:"status"`
	Version    string `json:"version"`
	SocketPath string `json:"messagingSocketPath"`
	Tmux       string `json:"tmux"`
	UpdatedAt  int64  `json:"updatedAt"`
}

func (e entry) session() Session {
	return Session{
		ID: e.SessionID, PID: e.PID, Name: e.Name, Cwd: e.Cwd, Kind: e.Kind, Status: e.Status,
		Version: e.Version, SocketPath: e.SocketPath, Tmux: e.Tmux, UpdatedAt: time.UnixMilli(e.UpdatedAt),
	}
}

func (r *Registry) Live() ([]Session, error) {
	entries, err := r.read()
	if err != nil {
		return nil, err
	}
	var live []Session
	for _, s := range entries {
		if reason := r.deadReason(s); reason != nil {
			r.log.Debug("session hidden", "session", s.ID, "pid", s.PID, "reason", reason)
			continue
		}
		live = append(live, s)
	}
	slices.SortFunc(live, func(a, b Session) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	return live, nil
}

func (r *Registry) Find(id string) (Session, error) {
	entries, err := r.read()
	if err != nil {
		return Session{}, err
	}
	for _, s := range entries {
		if s.ID != id {
			continue
		}
		if reason := r.deadReason(s); reason != nil {
			r.log.Debug("session found but unreachable", "session", s.ID, "pid", s.PID, "reason", reason)
			return s, reason
		}
		r.log.Debug("session found", "session", s.ID, "pid", s.PID, "status", s.Status)
		return s, nil
	}
	r.log.Debug("session not in the registry", "session", id, "dir", r.dir)
	return Session{}, ErrNotFound
}

func (r *Registry) FindByPrefix(prefix string) (Session, error) {
	entries, err := r.read()
	if err != nil {
		return Session{}, err
	}
	var matches []Session
	for _, s := range entries {
		if strings.HasPrefix(s.ID, prefix) {
			matches = append(matches, s)
		}
	}
	switch len(matches) {
	case 0:
		return Session{}, ErrNotFound
	case 1:
		r.log.Debug("session found by prefix", "prefix", prefix, "session", matches[0].ID)
		return matches[0], nil
	}
	return Session{}, fmt.Errorf("%d sessions start with %q: %w", len(matches), prefix, ErrAmbiguous)
}

func (r *Registry) deadReason(s Session) error {
	switch {
	case !r.probe.ProcessAlive(s.PID):
		return ErrNotLive
	case s.SocketPath == "":
		return ErrNoInbox
	case !r.probe.IsSocket(s.SocketPath):
		return ErrNotLive
	}
	return nil
}

func (r *Registry) read() ([]Session, error) {
	files, err := os.ReadDir(r.dir)
	if os.IsNotExist(err) {
		r.log.Debug("session registry missing", "dir", r.dir)
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read session registry %s: %w", r.dir, err)
	}
	var sessions []Session
	for _, file := range files {
		if file.IsDir() || !strings.HasSuffix(file.Name(), ".json") {
			continue
		}
		s, ok := r.load(filepath.Join(r.dir, file.Name()))
		if ok {
			sessions = append(sessions, s)
		}
	}
	return sessions, nil
}

func (r *Registry) load(path string) (Session, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		r.log.Warn("session file unreadable", "path", path, "error", err)
		return Session{}, false
	}
	var e entry
	if err := json.Unmarshal(raw, &e); err != nil {
		r.log.Warn("session file skipped", "path", path, "reason", "not valid JSON", "error", err)
		return Session{}, false
	}
	if e.SessionID == "" || e.PID == 0 {
		r.log.Warn("session file skipped", "path", path, "reason", "no session id or pid")
		return Session{}, false
	}
	return e.session(), true
}
