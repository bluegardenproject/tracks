package tracks

import (
	"context"

	"github.com/bluegardenproject/tracks/internal/episode"
	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/side"
	"github.com/bluegardenproject/tracks/internal/track"
)

// sideChanged starts side track t's new episode as its status turns to
// to: WatchSides tells its main track when it needs someone.
func (s *Service) sideChanged(t track.Track, to track.Status) {
	if !side.Is(t) || to == t.Status() {
		return
	}
	s.episodeMu.Lock()
	defer s.episodeMu.Unlock()
	if s.episodes == nil {
		s.episodes = map[string]episode.Episode{}
	}
	if ep, ok := s.episodes[t.ID]; ok && ep.Status == to {
		// WatchSides read it already.
		return
	}
	s.episodes[t.ID] = episode.Began(to, s.now())
}

// WatchSides tells each open main track, with an event that wakes its
// agent, when one of its side tracks needs someone: its agent exited,
// or has waited for an answer in its window for episode.Wait. Once an
// episode, as episode.Step decides.
func (s *Service) WatchSides(ctx context.Context) error {
	// Held from the read on, so a status read before Report changed it
	// can't start an episode over that Report already started.
	s.episodeMu.Lock()
	defer s.episodeMu.Unlock()
	open, err := s.Store.OpenTracks(ctx)
	if err != nil {
		return err
	}
	opened := map[string]bool{}
	for _, t := range open {
		opened[t.ID] = true
	}
	now := s.now()
	if s.episodes == nil {
		s.episodes = map[string]episode.Episode{}
	}
	var codes map[string]string
	for _, t := range open {
		if !side.Is(t) {
			continue
		}
		status := t.Status()
		ep, ok := s.episodes[t.ID]
		if !ok {
			ep = episode.Found(status, now)
		}
		next, post := episode.Step(ep, status, now)
		if post && !opened[t.Parent] {
			// A main track that ended hears of it once it's back.
			next.Told, post = false, false
		}
		if post && status == track.Error && codes == nil {
			if codes, err = s.exitCodes(); err != nil {
				return err
			}
		}
		if post {
			if err := s.alert(ctx, t, status, codes[t.ID]); err != nil {
				return err
			}
		}
		s.episodes[t.ID] = next
	}
	for id := range s.episodes {
		if !opened[id] {
			delete(s.episodes, id)
		}
	}
	return nil
}

// alert posts on side track t's main track's relay the event that t is
// in status, which needs someone; code is what its agent exited with.
func (s *Service) alert(ctx context.Context, t track.Track, status track.Status, code string) error {
	body, ok := side.Alert(t, status, code)
	if !ok {
		return nil
	}
	m := relay.Message{From: relay.TracksHandle, To: relay.TrackHandle, Kind: relay.Event, Body: body, At: s.now()}
	if status == track.ActionRequired {
		m.Outcome = relay.NeedsInput
	}
	for _, pr := range t.PRs {
		if !pr.Attached() && len(m.Refs.PRs) < relay.MaxRefs {
			m.Refs.PRs = append(m.Refs.PRs, pr.URL)
		}
	}
	_, err := s.Store.AddRelayMessage(ctx, t.Parent, m)
	return err
}

// exitCodes are what the agents of the tracks with a window exited
// with, by track ID; "" while one runs.
func (s *Service) exitCodes() (map[string]string, error) {
	infos, err := s.Windows.List()
	if err != nil {
		return nil, err
	}
	codes := map[string]string{}
	for _, in := range infos {
		codes[in.Track] = in.Exit
	}
	return codes, nil
}
