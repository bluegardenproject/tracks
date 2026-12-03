package tracks

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/track"
)

// filtered is how many tracks Station lists at most with a filter on.
const filtered = 500

// Station is what Station lists, and the filter it's under: with none
// on, List's tracks; else every track the filter picks. Either way
// they're in the order they were created, so a track keeps its place
// when its status changes.
func (s *Service) Station(ctx context.Context) ([]Listed, track.Filter, error) {
	f, err := s.Store.Filter(ctx)
	if err != nil {
		return nil, f, err
	}
	drafts, err := s.drafts(ctx, f, s.now())
	if err != nil {
		return nil, f, err
	}
	if !f.On() {
		listed, err := s.List(ctx)
		if err != nil {
			return nil, f, err
		}
		listed = append(listed, drafts...)
		byCreation(listed)
		return listed, f, s.markStation(ctx, listed)
	}
	found, err := s.Store.FilteredTracks(ctx, f, s.now(), filtered)
	if err != nil {
		return nil, f, err
	}
	infos, err := s.Windows.List()
	if err != nil {
		return nil, f, err
	}
	out := make([]Listed, len(found))
	for i, t := range found {
		out[i] = Listed{Track: t}
		for _, in := range infos {
			if in.Track == t.ID && t.Open() {
				out[i].Window, out[i].Number = in.Window, in.Number
			}
		}
	}
	out = append(out, drafts...)
	byCreation(out)
	return out, f, s.markStation(ctx, out)
}

// markStation sets what only Station knows of each of listed: its open
// decisions and whether its side tracks are unfolded.
func (s *Service) markStation(ctx context.Context, listed []Listed) error {
	counts, err := s.decisionCounts(ctx)
	if err != nil {
		return err
	}
	unfolded, err := s.Store.Unfolded(ctx)
	if err != nil {
		return err
	}
	for i := range listed {
		if listed[i].Draft == nil {
			listed[i].Decisions = counts[listed[i].ID]
			listed[i].Unfolded = unfolded[listed[i].ID]
		}
	}
	return nil
}

// SetUnfolded shows track id's side tracks in Station unfolded, or
// folds them again, the default.
func (s *Service) SetUnfolded(ctx context.Context, id string, unfolded bool) error {
	err := s.Store.SetUnfolded(ctx, id, unfolded)
	if errors.Is(err, store.ErrNotFound) {
		return Problem("That track is gone.")
	}
	return err
}

// byCreation sorts listed oldest first. IDs start with the time a
// track was created, so they settle ties.
func byCreation(listed []Listed) {
	slices.SortFunc(listed, func(a, b Listed) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID))
	})
}

// Filter is Station's filter; the zero Filter when none is on.
func (s *Service) Filter(ctx context.Context) (track.Filter, error) {
	return s.Store.Filter(ctx)
}

// SetFilter puts Station under f, until it's cleared with the zero
// Filter.
func (s *Service) SetFilter(ctx context.Context, f track.Filter) error {
	if err := f.Check(); err != nil {
		return Problem(err.Error())
	}
	return s.Store.SetFilter(ctx, f)
}
