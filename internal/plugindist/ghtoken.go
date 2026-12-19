package plugindist

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const ghTokenWindow = 5 * time.Second

type ghLookup func(ctx context.Context) (string, error)

type ghToken struct {
	lookup ghLookup
	log    *slog.Logger
	once   sync.Once
	token  string
}

func newGHToken(lookup ghLookup, log *slog.Logger) *ghToken {
	return &ghToken{lookup: lookup, log: logger(log)}
}

func (g *ghToken) Get(ctx context.Context) string {
	g.once.Do(func() {
		token, err := g.lookup(ctx)
		if err != nil {
			g.log.DebugContext(ctx, "no github token from the gh cli", "error", err)
			return
		}
		g.token = token
		g.log.DebugContext(ctx, "using the github token of the gh cli")
	})
	return g.token
}

func ghAuthToken(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, ghTokenWindow)
	defer cancel()
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "gh", "auth", "token", "--hostname", "github.com")
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if detail := strings.TrimSpace(stderr.String()); detail != "" {
			return "", fmt.Errorf("%w: %s", err, detail)
		}
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
