package tracks

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/bluegardenproject/tracks/internal/mergeplan"
	"github.com/bluegardenproject/tracks/internal/side"
	"github.com/bluegardenproject/tracks/internal/track"
)

// PollPRs asks GitHub about the tracks' pull requests, in one poll:
// the PRs from the branches of Work tracks that aren't closed, which
// finds those opened by hand, and every PR not yet merged or closed,
// whatever its track's status, with their review threads, which
// CountComments counts. What changed on an open Work track's PR goes
// to its relay as @github's events. ErrNoGH means nothing was asked.
func (s *Service) PollPRs(ctx context.Context) (err error) {
	if s.GitHub == nil {
		return nil
	}
	// What the PRs saved say, restacked and told whichever way the poll
	// ends: a merge or an event saved is never seen again.
	found := &pollFound{}
	var pollAns Answer
	defer func() {
		// Saved is saved: told even when the poll is cancelled.
		done := context.WithoutCancel(ctx)
		s.dropEchoes(done, found)
		s.notifyChanges(done, found.changes)
		err = errors.Join(err, s.restackMerged(done, found.merged), s.tellEvents(done, found.events, found.facts), s.endSettledTrains(done, found.settled))
		if found.facts != nil {
			err = errors.Join(err, s.settleHolds(done, found.facts))
		}
		err = errors.Join(err, s.dropMergedThreads(done, found.merged))
		if len(pollAns.PRs) > 0 && ctx.Err() == nil {
			err = errors.Join(err, s.driveMergePlans(ctx, pollAns))
		}
	}()
	tracks, err := s.branchTracks(ctx)
	if err != nil {
		return err
	}
	var errs []error
	type branch struct {
		t track.Track
		q BranchQuery
	}
	var branches []branch
	var q Query
	asking := map[BranchQuery]bool{}
	// A checkout gh couldn't place is asked about once a poll.
	unplaced := map[string]bool{}
	for _, t := range tracks {
		for _, r := range t.Repos {
			if r.Branch == "" || unplaced[r.Path] {
				continue
			}
			repo, err := s.gitHubRepo(ctx, r.Path)
			if errors.Is(err, ErrNoGH) || ctx.Err() != nil {
				return errors.Join(err, ctx.Err())
			} else if err != nil {
				unplaced[r.Path] = true
				errs = append(errs, fmt.Errorf("%s in %s: %w", t.Name, r.Name, err))
				continue
			}
			b := branch{t, BranchQuery{Repo: repo, Branch: r.Branch}}
			branches = append(branches, b)
			if !asking[b.q] {
				asking[b.q] = true
				q.Branches = append(q.Branches, b.q)
			}
		}
	}
	unsettled, err := s.Store.UnsettledPRs(ctx)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, p := range unsettled {
		if !seen[p.URL] {
			seen[p.URL] = true
			q.PRs = append(q.PRs, p.PR)
		}
	}
	if activePlans, err := s.Store.ActiveMergePlans(ctx); err == nil {
		for _, plan := range activePlans {
			for _, it := range plan.Items {
				if it.State == mergeplan.ItemMerged || seen[it.URL] {
					continue
				}
				seen[it.URL] = true
				q.PRs = append(q.PRs, track.PR{URL: it.URL, Repo: it.Repo, Number: it.Number})
			}
		}
	}
	if holds, err := s.Store.SideHolds(ctx); err == nil {
		s.keepHeld(holds)
		for _, h := range holds {
			if pr, ok := track.ParsePR(h.URL); ok && !seen[h.URL] && !h.Dead {
				seen[h.URL] = true
				q.PRs = append(q.PRs, pr)
			}
		}
	}
	if len(q.Branches)+len(q.PRs) == 0 {
		return errors.Join(errs...)
	}
	answer, err := s.GitHub.Poll(ctx, q)
	if errors.Is(err, ErrNoGH) || ctx.Err() != nil {
		return errors.Join(err, ctx.Err())
	} else if err != nil {
		errs = append(errs, err)
	}
	pollAns = answer
	found.facts = answer.PRs
	s.keepThreads(answer)

	// Read after GitHub's answer, which takes a while: a track opened
	// meanwhile gets its events, one ended doesn't.
	open, err := s.Store.OpenTracks(ctx)
	if err != nil {
		return err
	}
	current := map[string]track.Track{}
	for _, t := range open {
		current[t.ID] = t
	}
	asked := map[[2]string]bool{}
	for _, b := range branches {
		// As it is now: resumed or ended during the poll.
		if now, ok := current[b.t.ID]; ok {
			b.t = now
		} else if b.t.Open() {
			if now, err := s.Store.Track(ctx, b.t.ID); err == nil {
				b.t = now
			}
		}
		for _, f := range answer.Branches[b.q] {
			pr := f.PR
			pr.CheckedAt = s.now()
			was, err := s.Store.SavePR(ctx, b.t.ID, pr, pr.CheckedAt)
			if err != nil {
				return err
			}
			found.change(prChange{b.t.ID, b.t.Name, pr, was})
			var post *track.Track
			if b.t.Open() || side.Is(b.t) {
				post = &b.t
			}
			if err := s.prHealth(ctx, b.t.ID, pr, was, post, found); err != nil {
				return err
			}
			asked[[2]string{b.t.ID, pr.URL}] = true
		}
	}
	working := map[string]*track.Track{}
	for _, t := range open {
		if t.Kind == track.Work {
			working[t.ID] = &t
		}
	}
	// An ended side track's own PRs still tell its main track.
	sides := map[string]*track.Track{}
	for _, p := range unsettled {
		f, ok := answer.PRs[p.URL]
		if !ok || asked[[2]string{p.TrackID, p.URL}] {
			continue
		}
		var post *track.Track
		if p.Attached() {
			// Skip if detached while the poll was in flight so SavePR doesn't resurrect it.
			cur, ok := current[p.TrackID]
			if !ok {
				if tr, err := s.Store.Track(ctx, p.TrackID); err == nil {
					cur = tr
				}
			}
			stillAttached := false
			for _, pr := range cur.PRs {
				if pr.URL == p.URL && pr.Attached() {
					stillAttached = true
					break
				}
			}
			if !stillAttached {
				continue
			}
			// Any open track (Work, Plan, Ask, ...) hears @github events
			// on its attached PRs; ended tracks do not.
			if ok {
				post = &cur
			}
		} else {
			post = working[p.TrackID]
			if post == nil {
				t, seen := sides[p.TrackID]
				if !seen {
					if found, err := s.Store.Track(ctx, p.TrackID); err == nil && found.Kind == track.Work && side.Is(found) {
						t = &found
					}
					sides[p.TrackID] = t
				}
				post = t
			}
		}
		p.State, p.Health, p.CheckedAt = f.State, f.Health, s.now()
		was, err := s.Store.SavePR(ctx, p.TrackID, p.PR, p.CheckedAt)
		if err != nil {
			return err
		}
		found.change(prChange{p.TrackID, "", p.PR, was})
		if err := s.prHealth(ctx, p.TrackID, p.PR, was, post, found); err != nil {
			return err
		}
	}
	return errors.Join(errs...)
}

// pollFound is what a poll found on the PRs it saved: their merges, to
// restack on, their transitions to merged or closed, to end trains on,
// their events, to tell once it restacked, and their changes of state,
// to notify of, and what it read of the PRs it asked for.
type pollFound struct {
	merged  []mergedPR
	settled []settledPR
	events  []polledEvent
	changes []prChange
	// facts is what the poll read of each PR it asked for by its link;
	// nil when it didn't get as far as asking.
	facts map[string]PRFacts
}

// settledPR is track id's PR at url that a poll saw become merged or
// closed.
type settledPR struct {
	id, url string
}

// prChange is track id's PR pr, which was in state was; name is the
// track's, "" until it's looked up.
type prChange struct {
	id, name string
	pr       track.PR
	was      track.PRState
}

// change keeps c when it's a change to notify of.
func (f *pollFound) change(c prChange) {
	if _, ok := prNotice(c.id, c.name, c.pr, c.was); ok {
		f.changes = append(f.changes, c)
	}
}

// notifyChanges notifies of changes, which a poll found.
func (s *Service) notifyChanges(ctx context.Context, changes []prChange) {
	for _, c := range changes {
		if c.name != "" {
			s.notify(prNotice(c.id, c.name, c.pr, c.was))
			continue
		}
		_ = s.notifyPR(ctx, c.id, c.pr, c.was)
	}
}

// mergedPR is a PR a poll saw merge, track id's.
type mergedPR struct {
	id string
	pr track.PR
}

// restackMerged restacks on merged, the PRs a poll saw merge, once it
// saved them all.
func (s *Service) restackMerged(ctx context.Context, merged []mergedPR) error {
	var errs []error
	for _, m := range merged {
		pr := m.pr
		pr.Health.Base = finalBase(pr, merged)
		errs = append(errs, s.restack(ctx, m.id, pr))
	}
	return errors.Join(errs...)
}

// finalBase is where pr's merge ends up: its base, or, when the PR into
// that base merged in the same poll too, that one's, and so on. A track
// stacked on pr then restacks onto the branch that's left, not one
// merged away under it.
func finalBase(pr track.PR, merged []mergedPR) string {
	base := pr.Health.Base
	for range merged {
		next := ""
		for _, m := range merged {
			if strings.EqualFold(m.pr.Repo, pr.Repo) && m.pr.Health.HeadBranch == base && m.pr.Health.Base != "" {
				next = m.pr.Health.Base
				break
			}
		}
		if next == "" || next == base {
			break
		}
		base = next
	}
	return base
}

// keepThreads keeps the comments that wait on each PR not merged or
// closed, as a poll read them (open review threads, and the top-level
// comments and review bodies that wait), for CountComments; a PR it
// couldn't read keeps the last count.
func (s *Service) keepThreads(a Answer) {
	waiting := map[string]int{}
	ignored := s.ignoredCommenters()
	for url, f := range a.PRs {
		waiting[url] = waitingOn(f, ignored)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.threads == nil {
		s.threads = map[string]int{}
	}
	for _, list := range a.Branches {
		for _, f := range list {
			// Read without their threads.
			if f.State.Settled() && !s.heldPRs[f.URL] {
				delete(s.threads, f.URL)
			}
		}
	}
	for _, f := range a.PRs {
		if f.State.Settled() && !s.heldPRs[f.URL] {
			delete(s.threads, f.URL)
		} else {
			s.threads[f.URL] = waiting[f.URL]
		}
		s.keepMethods(f.Repo, f.Allowed)
	}
}

// keepMethods keeps the merge methods repo allows. The caller holds s.mu.
func (s *Service) keepMethods(repo string, allowed mergeplan.AllowedMethods) {
	if s.methods == nil {
		s.methods = map[string]mergeplan.AllowedMethods{}
	}
	s.methods[strings.ToLower(repo)] = allowed
}

// branchUpdate is how an agent updates a branch in GitHub repo: merging
// the base in, rebasing, or checking first when no poll has read the
// repo's merge methods.
func (s *Service) branchUpdate(repo string) mergeplan.Update {
	s.mu.Lock()
	defer s.mu.Unlock()
	allowed, known := s.methods[strings.ToLower(repo)]
	return mergeplan.BranchUpdate(allowed, known)
}

// gitHubRepo is the GitHub repo of the checkout at path, asked of gh once.
func (s *Service) gitHubRepo(ctx context.Context, path string) (string, error) {
	s.mu.Lock()
	repo, ok := s.repoNames[path]
	s.mu.Unlock()
	if ok {
		return repo, nil
	}
	if s.GitHub == nil {
		return "", ErrNoGH
	}
	repo, err := s.GitHub.RepoOf(ctx, path)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	if s.repoNames == nil {
		s.repoNames = map[string]string{}
	}
	s.repoNames[path] = repo
	s.mu.Unlock()
	return repo, nil
}

// prHealth records pr's health, as track id's, which was in state was,
// drops the instructions it made moot, and posts @github's events on
// what changed when post is the track: an open Work track, or a side
// track that ended with its PR open, whose main track hears them.
func (s *Service) prHealth(ctx context.Context, id string, pr track.PR, was track.PRState, post *track.Track, found *pollFound) error {
	if !pr.Attached() {
		// A merged PR's comments may keep its side track open, which the
		// poll decides once it saved them all: until then, and for as
		// long as they do, their instructions wait (dropMergedThreads).
		keep := pr.State == track.PRMerged && (was == track.PROpen || was == track.PRDraft || s.isHeld(pr.URL))
		if err := s.dropDoneKeeping(ctx, pr, keep); err != nil {
			return err
		}
		if pr.State == track.PRMerged && (was == track.PROpen || was == track.PRDraft) {
			// After the whole poll is saved: a side track stacked on it whose
			// own PR merged in the same poll has nothing to restack.
			found.merged = append(found.merged, mergedPR{id, pr})
		}
		if pr.State.Settled() && !was.Settled() {
			found.settled = append(found.settled, settledPR{id, pr.URL})
		}
	}
	before := pr.Health
	if !pr.State.Settled() {
		var err error
		if before, err = s.Store.SavePRHealth(ctx, id, pr.URL, pr.Health); err != nil {
			return err
		}
	}
	if post == nil {
		return nil
	}
	// Told once the poll queued its restacks: a conflict a restack
	// solves, as a merge below retargets a PR, is no event of its own.
	for _, e := range prEvents(pr, was, before) {
		found.events = append(found.events, polledEvent{*post, e})
	}
	return nil
}

// polledEvent is an event a poll found on track t's PR.
type polledEvent struct {
	t track.Track
	e ghEvent
}

// tellEvents tells events, which a poll found, once it restacked. A
// side track whose own PR merged is decided on first (sideSettled): it
// may be ended, when Settings → GitHub says to, and its merge event says
// what became of it.
func (s *Service) tellEvents(ctx context.Context, events []polledEvent, facts map[string]PRFacts) error {
	var errs []error
	merges := map[string][]track.PR{}
	for _, pe := range events {
		if pe.e.Kind == eventMerged && !pe.e.PR.Attached() {
			merges[pe.t.ID] = append(merges[pe.t.ID], pe.e.PR)
		}
	}
	for _, pe := range events {
		e := pe.e
		if (e.Kind == eventMerged || e.Kind == eventClosed) && !e.PR.Attached() {
			if s.sideSettled(ctx, pe.t, &e, facts, otherPRs(merges[pe.t.ID], e.PR.URL)) {
				// Its side track runs again first: its main track hears it then.
				continue
			}
		}
		errs = append(errs, s.githubEvent(ctx, pe.t, e))
	}
	return errors.Join(errs...)
}

// branchTracks are the Work tracks whose branches may get PRs: those
// not closed, among the open and the last ended ones.
func (s *Service) branchTracks(ctx context.Context) ([]track.Track, error) {
	open, err := s.Store.OpenTracks(ctx)
	if err != nil {
		return nil, err
	}
	done, err := s.Store.EndedTracks(ctx, ended)
	if err != nil {
		return nil, err
	}
	var out []track.Track
	for _, t := range append(open, done...) {
		if t.Kind == track.Work && !t.Archived() {
			out = append(out, t)
		}
	}
	return out, nil
}

// otherPRs are prs but the one at url.
func otherPRs(prs []track.PR, url string) []track.PR {
	var out []track.PR
	for _, pr := range prs {
		if pr.URL != url {
			out = append(out, pr)
		}
	}
	return out
}
