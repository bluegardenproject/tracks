package tracks

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/settings"
	"github.com/bluegardenproject/tracks/internal/side"
	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/track"
)

// keepHeld notes the PRs holds name as held, replacing what it knew.
func (s *Service) keepHeld(holds []store.SideHold) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.heldPRs = map[string]bool{}
	for _, h := range holds {
		if !h.Dead {
			s.heldPRs[h.URL] = true
		}
	}
}

// waitingIf is how many comments wait on a PR as the poll read it, f,
// if it did; 0 otherwise.
func (s *Service) waitingIf(f PRFacts, read bool) int {
	if !read {
		return 0
	}
	return s.waiting(f)
}

// keepHeldURL notes the PR at url as held, with the comments that wait
// on it as the poll that merged it read them, which it had to drop, as
// the PR settled.
func (s *Service) keepHeldURL(url string, waiting int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.heldPRs == nil {
		s.heldPRs = map[string]bool{}
	}
	s.heldPRs[url] = true
	if s.threads == nil {
		s.threads = map[string]int{}
	}
	s.threads[url] = waiting
}

// countDead is how many of holds are dead.
func countDead(holds []store.SideHold) int {
	n := 0
	for _, h := range holds {
		if h.Dead {
			n++
		}
	}
	return n
}

// isHeld reports whether the PR at url keeps a side track open.
func (s *Service) isHeld(url string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.heldPRs[url]
}

// dropMergedThreads drops the instructions about comments on PRs that
// merged, as the poll read them, unless a side track is held open for
// them: they wait as long as it is, and are dropped as they're answered.
func (s *Service) dropMergedThreads(ctx context.Context, merged []mergedPR) error {
	var errs []error
	for _, m := range merged {
		if !s.isHeld(m.pr.URL) {
			errs = append(errs, s.Store.DropInstructions(ctx, m.pr.URL, instructionKinds(settings.EventReviewThreads)...))
		}
	}
	return errors.Join(errs...)
}

// settleHolds goes through the side tracks' holds once a poll read the
// PRs in them again, facts: those that wait for their side track to run
// again are decided on as a merge seen live is, once it does, and those
// that keep a side track open for the comments on a merged PR end it
// once none waits.
func (s *Service) settleHolds(ctx context.Context, facts map[string]PRFacts) error {
	holds, err := s.Store.SideHolds(ctx)
	if err != nil {
		return err
	}
	var ids []string
	for _, h := range holds {
		if len(ids) == 0 || ids[len(ids)-1] != h.Track {
			ids = append(ids, h.Track)
		}
	}
	var errs []error
	for _, id := range ids {
		if err := s.settleHeld(ctx, id, facts); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// dropHeld forgets holds, and the instructions about comments on their
// PRs, which an answer made moot.
func (s *Service) dropHeld(ctx context.Context, holds []store.SideHold) error {
	var errs []error
	for _, h := range holds {
		errs = append(errs, s.Store.DropInstructions(ctx, h.URL, instructionKinds(settings.EventReviewThreads)...))
	}
	return errors.Join(append(errs, s.dropHolds(ctx, holds))...)
}

// holdsOf are side track id's holds, as saved now.
func (s *Service) holdsOf(ctx context.Context, id string) ([]store.SideHold, error) {
	all, err := s.Store.SideHolds(ctx)
	var out []store.SideHold
	for _, h := range all {
		if h.Track == id {
			out = append(out, h)
		}
	}
	return out, err
}

// dropHolds forgets holds.
func (s *Service) dropHolds(ctx context.Context, holds []store.SideHold) error {
	var errs []error
	for _, h := range holds {
		errs = append(errs, s.Store.DropSideHold(ctx, h.Track, h.URL))
	}
	return errors.Join(errs...)
}

// settleHeld goes through side track id's holds: see settleHolds.
func (s *Service) settleHeld(ctx context.Context, id string, facts map[string]PRFacts) error {
	holds, err := s.holdsOf(ctx, id)
	if err != nil {
		return err
	}
	t, err := s.Store.Track(ctx, id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return nil
	case err != nil:
		return err
	case !side.Is(t):
		return s.dropHolds(ctx, holds)
	case !t.Open() && !t.Interrupted:
		// Ended meanwhile: its main track still hears what it hadn't been
		// told, once the poll read it.
		return s.tellEnded(ctx, t, holds, facts)
	case !t.Open():
		// Once it runs again.
		return nil
	}
	main, err := s.Store.Track(ctx, t.Parent)
	switch {
	case errors.Is(err, store.ErrNotFound) || err == nil && !main.Open() && !main.Interrupted:
		return s.dropHeld(ctx, holds)
	case err != nil:
		return err
	case !main.Open():
		return nil
	}
	var errs []error
	var settling []track.PR
	for _, h := range holds {
		if f, ok := facts[h.URL]; ok && !h.Told && f.State == track.PRMerged {
			settling = append(settling, f.PR)
		}
	}
	for _, h := range holds {
		if h.Told {
			continue
		}
		f, ok := facts[h.URL]
		if !ok {
			continue
		}
		if err := s.Store.DropSideHold(ctx, id, h.URL); err != nil {
			errs = append(errs, err)
			continue
		}
		if !f.State.Settled() {
			continue
		}
		pr := f.PR
		e := prEvents(pr, track.PROpen, pr.Health)[0]
		if !s.sideSettled(ctx, t, &e, facts, otherPRs(settling, h.URL)) {
			errs = append(errs, s.githubEvent(ctx, t, e))
		}
		// Its comments' instructions wait only while it's held for them.
		if again, err := s.holdsOf(ctx, id); err == nil && !slices.ContainsFunc(again, func(a store.SideHold) bool { return a.URL == h.URL && !a.Dead }) {
			errs = append(errs, s.Store.DropInstructions(ctx, h.URL, instructionKinds(settings.EventReviewThreads)...))
		}
	}
	return errors.Join(append(errs, s.endHeld(ctx, id, facts))...)
}

// tellEnded tells the main track of the PRs of side track t, which ended,
// that settled while it couldn't be told, and forgets its holds: they've
// no decision left to wait for. A PR the poll didn't read keeps its hold.
func (s *Service) tellEnded(ctx context.Context, t track.Track, holds []store.SideHold, facts map[string]PRFacts) error {
	if main, err := s.Store.Track(ctx, t.Parent); err == nil && !main.Open() && main.Interrupted {
		// Once it's back.
		return nil
	} else if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	var errs []error
	for _, h := range holds {
		if !h.Told {
			f, ok := facts[h.URL]
			if !ok {
				continue
			}
			if f.State.Settled() {
				pr := f.PR
				if err := s.githubEvent(ctx, t, prEvents(pr, track.PROpen, pr.Health)[0]); err != nil {
					errs = append(errs, err)
					continue
				}
			}
		}
		errs = append(errs, s.Store.DropSideHold(ctx, h.Track, h.URL))
	}
	return errors.Join(errs...)
}

// endHeld ends side track id once no comment waits on the merged PRs it's
// held open for and its own PRs are all settled; its main track hears
// that Tracks did.
func (s *Service) endHeld(ctx context.Context, id string, facts map[string]PRFacts) error {
	t, err := s.Store.Track(ctx, id)
	if err != nil || !t.Open() {
		return err
	}
	holds, err := s.holdsOf(ctx, id)
	if err != nil {
		return err
	}
	var held []side.Held
	var told, answered []store.SideHold
	var prs, urls []string
	dead := false
	for _, h := range holds {
		dead = dead || h.Dead
		pr, ok := track.ParsePR(h.URL)
		if !h.Told || h.Dead || !ok {
			continue
		}
		f, read := facts[h.URL]
		waiting := s.waitingIf(f, read)
		held = append(held, side.Held{Number: pr.Number, Waiting: waiting, Read: read})
		told = append(told, h)
		if read && waiting == 0 {
			answered = append(answered, h)
		}
		prs = append(prs, prName(pr))
		urls = append(urls, h.URL)
	}
	if len(held) == 0 {
		return nil
	}
	if end, _ := side.OnHeld(t, held); !end || dead {
		// What's answered holds nothing, whatever keeps it open: comments
		// elsewhere, or a PR that merged into a branch that had landed.
		return s.dropHeld(ctx, answered)
	}
	if len(told)+countDead(holds) < len(holds) {
		// A PR it's still to tell its main track of: that comes first,
		// and the answered ones wait for it.
		return nil
	}
	gh, err := s.githubSettings()
	switch {
	case err != nil:
		// A settings.yaml that doesn't read: nothing acts on its own.
		return nil
	case !gh.EndsOnMerge():
		return s.dropHeld(ctx, told)
	}
	// Moot now: it would be handed to the main track as one that
	// went unsaid.
	var errs []error
	for _, url := range urls {
		errs = append(errs, s.Store.DropInstructions(ctx, url, instructionKinds(settings.EventReviewThreads)...))
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	if err := s.End(ctx, id); err != nil {
		return err
	}
	if err := s.dropHolds(ctx, told); err != nil {
		return err
	}
	body := fmt.Sprintf("@%s, side track %s: no review threads or comments wait for an answer on %s any more.%s",
		t.Side, gitHubText(cmp.Or(t.Title, t.Name)), strings.Join(prs, ", "), mergeEndNote(true, "", nil))
	return s.postGitHub(ctx, t.Parent, body, relay.Event, urls[0])
}
