package tracks

import (
	"context"
	"errors"
	"slices"

	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/track"
)

// Listed is a track in Station's list: an open one and its window, or
// an ended one, without.
type Listed struct {
	track.Track
	Window string
	Number int // the window's index
	// Draft is set on a draft's row, whose Track is what was asked for.
	Draft *Draft `json:",omitempty"`
	// Decisions counts its open decisions; Station sets it.
	Decisions int `json:",omitempty"`
	// Unfolded says Station shows its side tracks unfolded; Station sets
	// it.
	Unfolded bool `json:",omitempty"`
}

// Status is the track's status, or Draft on a draft's row.
func (l Listed) Status() track.Status {
	if l.Draft != nil {
		return track.Draft
	}
	return l.Track.Status()
}

// List returns the open tracks whose windows exist, in window order,
// then the most recently ended ones.
func (s *Service) List(ctx context.Context) ([]Listed, error) {
	open, err := s.Store.OpenTracks(ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]track.Track, len(open))
	for _, t := range open {
		byID[t.ID] = t
	}
	infos, err := s.Windows.List()
	if err != nil {
		return nil, err
	}
	var out []Listed
	for _, in := range infos {
		if t, ok := byID[in.Track]; ok {
			out = append(out, Listed{Track: t, Window: in.Window, Number: in.Number})
		}
	}
	done, err := s.Store.EndedTracks(ctx, ended)
	if err != nil {
		return nil, err
	}
	for _, t := range done {
		out = append(out, Listed{Track: t})
	}
	return out, nil
}

// End closes id's window and records that it closed. Its worktrees
// stay. A main track ends only once its side tracks are settled.
func (s *Service) End(ctx context.Context, id string) error {
	t, release, err := s.hold(ctx, id)
	if err != nil {
		return err
	}
	defer release()
	if err := s.sidesSettled(ctx, t, "it ends"); err != nil {
		return err
	}
	infos, err := s.Windows.List()
	if err != nil {
		return err
	}
	// No Up may add a server while the window closes. Stopping can take
	// stopGrace, which Up and Down on other tracks wait out.
	s.serverMu.Lock()
	defer s.serverMu.Unlock()
	closed := false
	for _, in := range infos {
		if in.Track == id {
			if err := s.Windows.Close(in.Window); err != nil {
				return err
			}
			closed = true
		}
	}
	if !closed {
		if err := s.Windows.EndHidden(id); err != nil {
			return err
		}
	}
	if err := s.dropReview(ctx, id, "its track ended"); err != nil {
		return err
	}
	// Its agent is gone with its window.
	if err := s.Store.DropAgentTokens(ctx, id); err != nil {
		return err
	}
	return s.Report(ctx, id, track.Ended)
}

// Sweep keeps the records in step with the windows: an open track
// whose window is gone is recorded as ended, and an ended one whose
// window exists as open again, under the window's name. Busy tracks
// are left to their Resume, Archive or End, and a track being created
// has no row until its window is open.
func (s *Service) Sweep(ctx context.Context) error {
	open, err := s.Store.OpenTracks(ctx)
	if err != nil {
		return err
	}
	infos, err := s.Windows.List()
	if err != nil {
		return err
	}
	if !slices.Equal(infos, s.windows) {
		s.windows = slices.Clone(infos)
		s.Changes.Notify()
	}
	live := map[string]bool{}
	for _, in := range infos {
		live[in.Track] = true
	}
	isOpen := map[string]bool{}
	for _, t := range open {
		isOpen[t.ID] = true
		if !live[t.ID] && !s.isBusy(t.ID) {
			if err := s.Report(ctx, t.ID, track.Ended); err != nil {
				return err
			}
			// A window closed some other way than Close leaves the
			// track's trains, such as its reviewer, running.
			if err := s.Windows.EndHidden(t.ID); err != nil {
				return err
			}
			if err := s.dropReview(ctx, t.ID, "its track's window closed"); err != nil {
				return err
			}
		}
	}
	for _, in := range infos {
		if isOpen[in.Track] || s.isBusy(in.Track) {
			continue
		}
		t, err := s.Store.Track(ctx, in.Track)
		if errors.Is(err, store.ErrNotFound) {
			continue
		} else if err != nil {
			return err
		}
		if !t.Open() {
			if err := s.reopen(ctx, t.ID, in.Name); err != nil {
				return err
			}
		}
	}
	return nil
}
