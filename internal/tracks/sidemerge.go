package tracks

import (
	"context"
	"strings"

	"github.com/bluegardenproject/tracks/internal/side"
	"github.com/bluegardenproject/tracks/internal/track"
)

// endOnMerge ends side track t, whose PR pr merged, as `tracks side end`
// does, when Settings → GitHub says to, its main track is open to run
// it, and nothing else keeps it open (side.OnMerge). It returns what the
// merge event adds for the main track: that Tracks ended it, or why not;
// "" when there's nothing to add.
func (s *Service) endOnMerge(ctx context.Context, t track.Track, pr track.PR) string {
	if !side.Is(t) {
		return ""
	}
	if gh, err := s.githubSettings(); err != nil || !gh.EndsOnMerge() {
		// A settings.yaml that doesn't read: nothing acts on its own.
		return ""
	}
	if main, err := s.Store.Track(ctx, t.Parent); err != nil || !main.Open() {
		// No main track: the side track hears its events itself and
		// decides.
		return ""
	}
	// As saved by the poll: its other PRs too.
	now, err := s.Store.Track(ctx, t.ID)
	if err != nil {
		return ""
	}
	end, why := side.OnMerge(now, pr.URL)
	if !end {
		return mergeEndNote(false, why, nil)
	}
	return mergeEndNote(true, "", s.End(ctx, t.ID))
}

// mergeEndNote is what a side track's merge event adds once Tracks
// tried to end it (end), or left it open for why: that it ended, or why
// it didn't, err's message on one line.
func mergeEndNote(end bool, why string, err error) string {
	switch {
	case end && err == nil:
		return " Tracks ended the side track."
	case end:
		msg := strings.TrimSuffix(strings.Join(strings.Fields(err.Error()), " "), ".")
		return " Tracks couldn't end the side track: " + msg + "."
	case why != "":
		return " Tracks left the side track open: " + why + "."
	}
	return ""
}

// echoes tells which PRs of a poll's tracks are their side tracks' too,
// as a main track's agent announcing a side track's PR adds it to the
// main track's: the side track's copy tells of it, named. It reads each
// track's side tracks once.
type echoes struct {
	s     *Service
	sides map[string][]track.Track
}

// of reports whether track id's PR at url is one of id's side tracks'.
// One whose side tracks can't be read is its own.
func (e *echoes) of(ctx context.Context, id, url string) bool {
	sides, ok := e.sides[id]
	if !ok {
		sides, _ = e.s.Store.SideTracks(ctx, id)
		if e.sides == nil {
			e.sides = map[string][]track.Track{}
		}
		e.sides[id] = sides
	}
	return side.HasPR(sides, url)
}

// dropEchoes drops from found the merges, events and changes a poll
// found on a main track's copy of its side tracks' PRs, once it saved
// them all: the side tracks' tell them, notify of them, and restack on
// them, once.
func (s *Service) dropEchoes(ctx context.Context, found *pollFound) {
	e := &echoes{s: s}
	merged := found.merged[:0]
	for _, m := range found.merged {
		if !e.of(ctx, m.id, m.pr.URL) {
			merged = append(merged, m)
		}
	}
	found.merged = merged
	settled := found.settled[:0]
	for _, st := range found.settled {
		if !e.of(ctx, st.id, st.url) {
			settled = append(settled, st)
		}
	}
	found.settled = settled
	events := found.events[:0]
	for _, pe := range found.events {
		if !e.of(ctx, pe.t.ID, pe.e.PR.URL) {
			events = append(events, pe)
		}
	}
	found.events = events
	changes := found.changes[:0]
	for _, c := range found.changes {
		if !e.of(ctx, c.id, c.pr.URL) {
			changes = append(changes, c)
		}
	}
	found.changes = changes
}
