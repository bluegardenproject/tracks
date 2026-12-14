package tracks

import (
	"context"
	"errors"
	"strings"

	"github.com/bluegardenproject/tracks/internal/settings"
	"github.com/bluegardenproject/tracks/internal/side"
	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/track"
)

// sideSettled decides what Tracks does about side track t once its own
// PR e.PR merged or closed (e's kind), and changes e's words to tell the
// main track what it did. A merge ends the side track as `tracks side
// end` does, when Settings → GitHub says to and its main track is open
// to run it, unless side.OnMerge keeps it open: a merge into a branch
// that had landed already, comments still waiting on the PR (it's then
// held, see settleHolds) or another PR still open. A side track that
// isn't running, whose window closed with Tracks, decides once it runs
// again, and its main track hears of it then: deferred says so, and e
// isn't to be told now. facts are what the poll read of the PRs it asked
// for; siblings are the side track's other PRs that merged in the same
// poll, which its end waits for the decisions on.
func (s *Service) sideSettled(ctx context.Context, t track.Track, e *ghEvent, facts map[string]PRFacts, siblings []track.PR) (deferred bool) {
	if !side.Is(t) {
		return false
	}
	// As saved by the poll: its other PRs too.
	now, err := s.Store.Track(ctx, t.ID)
	if err != nil {
		return false
	}
	main, err := s.Store.Track(ctx, now.Parent)
	mainOpen := err == nil && main.Open()
	if !now.Open() {
		if now.Interrupted {
			// Told once it runs again, whether the main track is open now
			// or not: it decides then.
			if s.Store.AddSideHold(ctx, store.SideHold{Track: now.ID, URL: e.PR.URL}) != nil {
				return false
			}
			// Its comments' instructions wait for it to run again.
			f, read := facts[e.PR.URL]
			s.keepHeldURL(e.PR.URL, s.waitingIf(f, read))
			return true
		}
		return false
	}
	if e.Kind != eventMerged {
		return false
	}
	f, read := facts[e.PR.URL]
	m := s.mergeFacts(ctx, now, e.PR, f, read, facts)
	v := side.OnMerge(now, m)
	// A settings.yaml that doesn't read: nothing acts on its own. With
	// no main track, the side track hears its events itself and decides.
	gh, err := s.githubSettings()
	acts := err == nil && gh.EndsOnMerge() && mainOpen
	if v.Body != "" {
		e.Body = v.Body
		if acts {
			e.Body += " Tracks left the side track open."
			// Whatever else settles later, it stays open for the re-land.
			_ = s.Store.AddSideHold(ctx, store.SideHold{Track: now.ID, URL: e.PR.URL, Told: true, Dead: true})
		}
	}
	switch {
	case !acts:
	case v.End:
		if s.siblingsKeep(ctx, now, siblings, facts) || s.holdsBack(ctx, now, e.PR.URL) {
			// Their events tell why.
			return false
		}
		// Moot now: it would be handed to the main track as one that
		// went unsaid.
		_ = s.dropThreadInstructions(ctx, e.PR.URL, siblings, now.ID)
		e.Body += mergeEndNote(true, "", s.End(ctx, now.ID))
	case v.Hold:
		// Held for its own comments; those on its other PRs hold their own.
		if m.Read && m.Waiting > 0 {
			if err := s.Store.AddSideHold(ctx, store.SideHold{Track: now.ID, URL: e.PR.URL, Told: true}); err != nil {
				return false
			}
			s.keepHeldURL(e.PR.URL, m.Waiting)
		}
		e.Body += mergeEndNote(false, v.Why, nil)
	case v.Body == "":
		e.Body += mergeEndNote(false, v.Why, nil)
	}
	return false
}

// holdsBack reports whether side track t has a PR, but the one at url,
// that keeps it from ending on a merge: one that merged into a branch
// that had landed, or one that merged and its main track is still to be
// told of once it's run again, which ends it once it's decided. A closed
// one ends nothing.
func (s *Service) holdsBack(ctx context.Context, t track.Track, url string) bool {
	holds, err := s.holdsOf(ctx, t.ID)
	if err != nil {
		return true
	}
	for _, h := range holds {
		switch {
		case h.URL == url:
		case h.Dead:
			return true
		case !h.Told:
			for _, pr := range t.PRs {
				if pr.URL == h.URL && pr.State == track.PRMerged {
					return true
				}
			}
		}
	}
	return false
}

// siblingsKeep reports whether side track t stays open for one of its
// PRs that merged along with the one being settled, siblings: it merged
// into a branch that had landed, or comments wait on it.
func (s *Service) siblingsKeep(ctx context.Context, t track.Track, siblings []track.PR, facts map[string]PRFacts) bool {
	for _, sib := range siblings {
		f, read := facts[sib.URL]
		if side.OnMerge(t, s.mergeFacts(ctx, t, sib, f, read, facts)) != (side.Verdict{End: true}) {
			return true
		}
	}
	return false
}

// dropThreadInstructions drops the waiting instructions about comments
// on the PR at url, on its siblings and on the PRs side track id is held
// open for.
func (s *Service) dropThreadInstructions(ctx context.Context, url string, siblings []track.PR, id string) error {
	urls := []string{url}
	for _, sib := range siblings {
		urls = append(urls, sib.URL)
	}
	if holds, err := s.holdsOf(ctx, id); err == nil {
		for _, h := range holds {
			urls = append(urls, h.URL)
		}
	}
	var errs []error
	for _, u := range urls {
		errs = append(errs, s.Store.DropInstructions(ctx, u, instructionKinds(settings.EventReviewThreads)...))
	}
	return errors.Join(errs...)
}

// mergeFacts is what side.OnMerge needs of side track t's own PR pr,
// which merged, as the poll read it, f, if it did; facts are what it
// read of the PRs the side track is held for.
func (s *Service) mergeFacts(ctx context.Context, t track.Track, pr track.PR, f PRFacts, read bool, facts map[string]PRFacts) side.Merge {
	m := side.Merge{URL: pr.URL, Number: pr.Number, Base: gitHubText(pr.Health.Base)}
	if read {
		m.Default, m.BaseLanded = gitHubText(f.DefaultBranch), f.BaseLanded
		m.Waiting, m.Read = s.waiting(f), true
	}
	if holds, err := s.Store.SideHolds(ctx); err == nil {
		for _, h := range holds {
			other, ok := track.ParsePR(h.URL)
			if !ok || h.Track != t.ID || !h.Told || h.Dead || h.URL == pr.URL {
				continue
			}
			// Answered since, or not yet read: it's the poll's word on it.
			if of, read := facts[h.URL]; !read || s.waiting(of) > 0 {
				m.Held = append(m.Held, other.Number)
			}
		}
	}
	return m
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
