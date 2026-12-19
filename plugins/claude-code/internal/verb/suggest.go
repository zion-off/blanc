package verb

import (
	"context"
	"fmt"
	"io"
	"log/slog"

	"github.com/zion-off/blanc/plugins/claude-code/internal/protocol"
	"github.com/zion-off/blanc/plugins/claude-code/internal/session"
	"github.com/zion-off/blanc/plugins/claude-code/internal/text"
)

const labelLimit = 60

type Suggest struct {
	sessions session.Source
	shorten  func(string) string
	log      *slog.Logger
}

func NewSuggest(sessions session.Source, shorten func(string) string, log *slog.Logger) Suggest {
	return Suggest{sessions: sessions, shorten: shorten, log: log}
}

func (s Suggest) Run(_ context.Context, _ []string, in io.Reader, out io.Writer) error {
	if _, err := protocol.Decode[protocol.SuggestRequest](in); err != nil {
		return err
	}
	live, err := s.sessions.Live()
	if err != nil {
		return fmt.Errorf("list sessions: %w", err)
	}
	suggestions := make([]protocol.Suggestion, 0, len(live)+1)
	for _, found := range live {
		suggestions = append(suggestions, s.suggestion(found))
	}
	suggestions = append(suggestions, protocol.Suggestion{
		ID: session.NewID, Label: "New Claude", Detail: "starts a new session",
	})
	s.log.Info("sessions suggested", "live", len(live))
	return protocol.Encode(out, protocol.Suggestions{Suggestions: suggestions})
}

func (s Suggest) suggestion(found session.Session) protocol.Suggestion {
	label := text.OneLine(found.Name, labelLimit)
	if label == "" {
		label = found.ID
	}
	return protocol.Suggestion{
		ID:     found.ID,
		Label:  label,
		Detail: text.OneLine(fmt.Sprintf("%s · %s", found.Status, s.shorten(found.Cwd)), 0),
	}
}
