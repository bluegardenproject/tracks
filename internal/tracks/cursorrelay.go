package tracks

import (
	"context"

	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/relay"
)

// CursorRelayHint offers new mail at a tool boundary without typing into
// the pane. RelayRead is still the only acknowledgement from the agent.
func (s *Service) CursorRelayHint(ctx context.Context, id, chat string) (string, error) {
	s.reporting.Lock()
	defer s.reporting.Unlock()
	t, err := s.Store.Track(ctx, id)
	if err != nil || !t.Open() || t.Exit != "" || t.Waiting || t.Engine != agents.Cursor.ID ||
		chat == "" || t.Session != chat || !s.inTurn(id) {
		return "", err
	}
	s.mu.Lock()
	after := max(s.cursorHinted[id], s.pointed[id])
	s.mu.Unlock()
	due, err := s.dueMessages(ctx, t, after, s.now(), 0)
	if err != nil || len(due) == 0 {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy[id] || s.pointed[id] > after {
		return "", nil
	}
	if s.cursorHinted == nil {
		s.cursorHinted = make(map[string]int64)
	}
	s.cursorHinted[id] = due[len(due)-1].ID
	return relay.Pointer(due), nil
}
