package tracks

import (
	"context"

	"github.com/bluegardenproject/tracks/internal/decision"
	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/side"
)

// Unanswered are the questions main track id's open side tracks asked
// it that it hasn't answered, oldest first: an ended side track waits
// for nothing, and can't be sent an answer.
func (s *Service) Unanswered(ctx context.Context, id string) ([]side.Question, error) {
	sides, err := s.Store.SideTracks(ctx, id)
	if err != nil {
		return nil, err
	}
	var handles []string
	for _, st := range sides {
		if st.Open() {
			handles = append(handles, st.Side)
		}
	}
	if len(handles) == 0 {
		return nil, nil
	}
	log, err := s.Store.RelayLog(ctx, id)
	if err != nil {
		return nil, err
	}
	return side.Unanswered(log, handles), nil
}

// pending is what waits on main track id: the questions its open side
// tracks asked it that it hasn't answered, and its decisions waiting for
// the user.
func (s *Service) pending(ctx context.Context, id string) (side.Pending, error) {
	qs, err := s.Unanswered(ctx, id)
	if err != nil {
		return side.Pending{}, err
	}
	open, err := s.Store.TrackDecisions(ctx, id, true)
	if err != nil {
		return side.Pending{}, err
	}
	p := side.Pending{Questions: qs}
	// Tracks' own decisions are Tracks' to follow, not the agent's.
	for _, d := range open {
		if d.Asker == decision.AgentAsker {
			p.Decisions = append(p.Decisions, d.ID)
		}
	}
	return p, nil
}

// TellReopened tells each track Reopen reopened, other than its side
// tracks, what still waits on it, with an event from @tracks that wakes
// its agent; nothing when nothing does. Reopen runs once as Tracks
// starts again after it closed with tracks open, so each hears once:
// the daemon's own restarts, as after an upgrade, leave the windows
// open and reopen nothing. It returns the names of the tracks it told.
func (s *Service) TellReopened(ctx context.Context, reopened []Reopening) ([]string, error) {
	var told []string
	for _, r := range reopened {
		if r.Error != "" {
			continue
		}
		t, err := s.Store.Track(ctx, r.ID)
		if err != nil {
			return told, err
		}
		if side.Is(t) || !t.Open() {
			continue
		}
		p, err := s.pending(ctx, t.ID)
		if err != nil {
			return told, err
		}
		body, ok := side.Restarted(p)
		if !ok {
			continue
		}
		m := relay.Message{From: relay.TracksHandle, To: relay.TrackHandle, Kind: relay.Event, Body: body,
			Outcome: relay.NeedsInput, At: s.now()}
		if _, err := s.Store.AddRelayMessage(ctx, t.ID, m); err != nil {
			return told, err
		}
		told = append(told, t.Name)
	}
	return told, nil
}
