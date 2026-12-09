package tracks

import (
	"context"
	"time"

	"github.com/bluegardenproject/tracks/internal/episode"
	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/train"
)

// watchTrains tells track t, with an event that wakes its agent, when
// one of its trains needs someone: it exited without a report, or
// has waited for an answer in its pane for episode.Wait. Once an
// episode, as episode.Step decides, as for side tracks. A train that
// reported, or was ended, is no one's concern: it's Done, or gone. It
// marks the runs it read in seen. SyncTrains calls it with the trains
// it read, so a tick reads each pane once.
func (s *Service) watchTrains(ctx context.Context, t track.Track, trains []train.Train, runs []reviewerRunState,
	recs map[string]store.TrainRecord, seen map[string]bool) error {
	s.episodeMu.Lock()
	defer s.episodeMu.Unlock()
	now := s.now()
	if s.trainEpisodes == nil {
		s.trainEpisodes = map[string]episode.Episode{}
	}
	var firstErr error
	for _, tr := range trains {
		run := runOf(runs, tr.Handle)
		if run == "" {
			continue
		}
		seen[run] = true
		// Without its records, which are nil when they couldn't be read,
		// a train's start is unknown: the next tick tells.
		if t.ID == "" || recs == nil {
			continue
		}
		rec, hasRec := recs[tr.Handle]
		ep, ok := s.trainEpisodes[run]
		if !ok {
			ep = episode.Began(tr.Status, now)
			// A reviewer has no record: on the first pass it's taken for
			// an old one, after it for a new one.
			if hasRec && rec.At.Before(s.trainsWatched) || !hasRec && s.trainsFirst {
				// Started before Tracks looked: an exit was told then.
				ep = episode.Found(tr.Status, now)
			}
		}
		next, post := episode.Step(ep, tr.Status, now)
		if post {
			if err := s.alertTrain(ctx, t, tr, rec.Kind); err != nil {
				// Told again on the next tick.
				next.Told = false
				if firstErr == nil {
					firstErr = err
				}
			}
		}
		s.trainEpisodes[run] = next
	}
	return firstErr
}

// startTrainWatch notes when Tracks first looked at the trains, on
// SyncTrains' first pass, even with no track window to look at. Records
// keep milliseconds: a train started in that one began after.
func (s *Service) startTrainWatch() {
	s.episodeMu.Lock()
	defer s.episodeMu.Unlock()
	if s.trainsWatched.IsZero() {
		s.trainsWatched, s.trainsFirst = s.now().Truncate(time.Millisecond), true
	}
}

// forgetTrains ends the first pass and drops the episodes of the runs
// not in seen, trains that ended or whose track did.
func (s *Service) forgetTrains(seen map[string]bool) {
	s.episodeMu.Lock()
	defer s.episodeMu.Unlock()
	s.trainsFirst = false
	for run := range s.trainEpisodes {
		if !seen[run] {
			delete(s.trainEpisodes, run)
		}
	}
}

// alertTrain posts on track t's relay the event that its train tr, of
// kind, needs someone.
func (s *Service) alertTrain(ctx context.Context, t track.Track, tr train.Train, kind string) error {
	body, ok := train.Alert(tr, kind, tr.Status)
	if !ok {
		return nil
	}
	m := relay.Message{From: relay.TracksHandle, To: relay.TrackHandle, Kind: relay.Event, Body: body, At: s.now()}
	if tr.Status == track.ActionRequired {
		m.Outcome = relay.NeedsInput
	}
	_, err := s.Store.AddRelayMessage(ctx, t.ID, m)
	return err
}
