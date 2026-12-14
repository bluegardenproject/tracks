package tracks

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strconv"

	"github.com/bluegardenproject/tracks/internal/actions"
	"github.com/bluegardenproject/tracks/internal/remarks"
	"github.com/bluegardenproject/tracks/internal/settings"
	"github.com/bluegardenproject/tracks/internal/side"
	"github.com/bluegardenproject/tracks/internal/track"
)

// CountComments counts the comments that wait on each open track's
// agent (open review threads, and top-level comments and review bodies
// of others, newer than the author's last word), per PR not merged or
// closed, as PollPRs last read them; the Platform's Signals shows a
// button for each PR with some, and the change feed tells it when they
// changed. More of them on a Work track's PR is @github's event on its
// relay. A PR the poll couldn't read keeps its last count.
func (s *Service) CountComments(ctx context.Context) error {
	if s.GitHub == nil {
		return nil
	}
	open, err := s.Store.OpenTracks(ctx)
	if err != nil {
		return err
	}
	windows, err := s.trackWindows()
	if err != nil {
		return err
	}
	var errs []error
	for _, t := range open {
		window, ok := windows[t.ID]
		if !ok {
			continue
		}
		counts := s.polledThreads(t)
		attached := map[string]bool{}
		for _, pr := range t.PRs {
			if pr.Attached() {
				attached[pr.URL] = true
			}
		}
		s.mu.Lock()
		was := s.comments[t.ID]
		now := map[string]actions.Comments{}
		for url, n := range counts {
			if attached[url] {
				continue
			}
			now[url] = was[url].Next(n)
		}
		if s.comments == nil {
			s.comments = map[string]map[string]actions.Comments{}
		}
		s.comments[t.ID] = now
		// Compared under the lock: RunAction marks a PR's comments sent
		// in this map.
		changed := !maps.Equal(was, now)
		s.mu.Unlock()
		if changed {
			s.Changes.Notify()
		}
		// After the counts: an instruction typed meanwhile marks them
		// sent, which Next would undo.
		if err := s.threadsEvents(ctx, t, counts); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", t.Name, err))
		}
		// The footer has no buttons of its own now: a window opened
		// before the PRs' buttons moved to Signals loses its old ones.
		if err := s.Windows.Buttons(window, ""); err != nil {
			errs = append(errs, err)
		}
	}
	if err := s.endedSidesThreads(ctx, open); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// endedSidesThreads posts the review threads events of side tracks that
// ended with a PR still open, which go to their main tracks, and drops
// the instructions their answered threads made moot. open are the open
// tracks, counted already.
func (s *Service) endedSidesThreads(ctx context.Context, open []track.Track) error {
	unsettled, err := s.Store.UnsettledPRs(ctx)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, t := range open {
		seen[t.ID] = true
	}
	var errs []error
	for _, p := range unsettled {
		if seen[p.TrackID] {
			continue
		}
		seen[p.TrackID] = true
		t, err := s.Store.Track(ctx, p.TrackID)
		if err != nil || t.Kind != track.Work || !side.Is(t) {
			continue
		}
		if err := s.threadsEvents(ctx, t, s.polledThreads(t)); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", t.Name, err))
		}
	}
	return errors.Join(errs...)
}

// threadsEvents records the open threads counted on t's PRs, and posts
// @github's events for a Work track's PRs that have more than before.
// The first count is no event: the threads may have waited long.
func (s *Service) threadsEvents(ctx context.Context, t track.Track, counts map[string]int) error {
	echo := &echoes{s: s}
	for _, pr := range t.PRs {
		n, ok := counts[pr.URL]
		if !ok {
			continue
		}
		was, known, err := s.Store.SavePRThreads(ctx, t.ID, pr.URL, n)
		if err != nil {
			return err
		}
		if n == 0 && !pr.Attached() {
			// Answered: nothing to work through.
			if err := s.Store.DropInstructions(ctx, pr.URL, instructionKinds(settings.EventReviewThreads)...); err != nil {
				return err
			}
		}
		// A main track's copy of its side track's PR: the side track's
		// tells of it.
		if e, ok := threadsEvent(pr, was, n); known && ok && (pr.Attached() || t.Kind == track.Work) && !echo.of(ctx, t.ID, pr.URL) {
			if err := s.githubEvent(ctx, t, e); err != nil {
				return err
			}
		}
	}
	return nil
}

// waiting is how many comments on f's PR wait for an answer: its open
// review threads, and the top-level comments and review bodies that do,
// as remarks.Waiting says, with the status bots Settings → GitHub names
// left out.
func (s *Service) waiting(f PRFacts) int { return waitingOn(f, s.ignoredCommenters()) }

// ignoredCommenters are the status bots Settings → GitHub names; with a
// settings.yaml that doesn't read, none: the built-in ones only.
func (s *Service) ignoredCommenters() []string {
	g, _ := s.githubSettings()
	return g.IgnoreCommenters
}

func waitingOn(f PRFacts, ignored []string) int {
	return f.Threads + remarks.Waiting(f.Remarks, ignored)
}

// polledThreads are the open threads on each of t's unsettled PRs the
// poll read, by URL.
func (s *Service) polledThreads(t track.Track) map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	counts := map[string]int{}
	for _, pr := range t.PRs {
		if n, ok := s.threads[pr.URL]; ok && (!pr.State.Settled() || s.heldPRs[pr.URL]) {
			counts[pr.URL] = n
		}
	}
	return counts
}

// PRSignal is one of a track's PRs with open comments, for Signals: the
// PR, what its button does, and whether that's done, the prompt sent.
type PRSignal struct {
	Index      int
	PR, Action string
	URL        string
	Sent       bool
}

// prSignals are t's own PRs with open comments, as comments counted them.
func prSignals(t track.Track, comments map[string]actions.Comments) []PRSignal {
	repos := map[string]bool{}
	for _, pr := range t.PRs {
		if !pr.Attached() {
			repos[pr.Repo] = true
		}
	}
	var out []PRSignal
	for i, pr := range t.PRs {
		if pr.Attached() {
			continue
		}
		if c := comments[pr.URL]; c.Open > 0 {
			b := actions.Button{Index: i, Repo: pr.Repo, Number: pr.Number, Comments: c}
			out = append(out, PRSignal{Index: i, PR: b.PR(len(repos) > 1), Action: b.Action(), URL: pr.URL, Sent: c.Sent})
		}
	}
	return out
}

// WatchedPR is an open attached PR shown under Signals in the Platform.
type WatchedPR struct {
	PR  string
	URL string
}

// watchedPRs are t's unsettled attached PRs, for the Platform's Signals.
func watchedPRs(t track.Track) []WatchedPR {
	var out []WatchedPR
	for _, pr := range t.PRs {
		if pr.Attached() && !pr.State.Settled() {
			out = append(out, WatchedPR{PR: fmt.Sprintf("%s#%d", pr.Repo, pr.Number), URL: pr.URL})
		}
	}
	return out
}

// trackWindows are the open track windows by track ID.
func (s *Service) trackWindows() (map[string]string, error) {
	infos, err := s.Windows.List()
	if err != nil {
		return nil, err
	}
	windows := map[string]string{}
	for _, in := range infos {
		windows[in.Track] = in.Window
	}
	return windows, nil
}

// RunAction sends track id's agent the prompt of the button named
// button: to work through the open comments on one of its PRs. It
// returns the track's name, and refuses while the agent can't take a
// prompt or there's nothing to do: Problems say why.
func (s *Service) RunAction(ctx context.Context, id, button string) (string, error) {
	i, ok := actions.ParseRange(button)
	if !ok {
		return "", Problem("Tracks doesn't know the button " + button + ".")
	}
	t, err := s.Store.Track(ctx, id)
	if err != nil {
		return "", err
	}
	switch {
	case !t.Open():
		return t.Name, Problem(t.Name + " has ended.")
	case t.Exit != "":
		return t.Name, Problem(t.Name + "'s agent has exited.")
	case t.Waiting:
		return t.Name, Problem(t.Name + "'s agent is waiting on you: answer it first.")
	case i >= len(t.PRs):
		return t.Name, Problem(t.Name + " has no such PR.")
	}
	pr := t.PRs[i]
	if pr.Attached() {
		return t.Name, Problem("PR #" + strconv.Itoa(pr.Number) + " is only attached (watching).")
	}
	prompt, ok := actions.Prompt(t.Engine, pr.URL, s.asksBeforeHumanReplies(), s.branchUpdate(pr.Repo))
	if !ok {
		return t.Name, Problem(t.Name + "'s engine has no prompt for this.")
	}
	windows, err := s.trackWindows()
	if err != nil {
		return t.Name, err
	}
	window, ok := windows[id]
	if !ok {
		return t.Name, Problem(t.Name + " has no open window.")
	}

	s.mu.Lock()
	c := s.comments[id][pr.URL]
	switch {
	case c.Open == 0:
		s.mu.Unlock()
		return t.Name, Problem(t.Name + " has no open comments on PR #" + strconv.Itoa(pr.Number) + ".")
	case c.Sent:
		s.mu.Unlock()
		return t.Name, Problem(t.Name + "'s agent already has PR #" + strconv.Itoa(pr.Number) + "'s comments.")
	}
	s.setSent(id, pr.URL, true)
	s.mu.Unlock()

	if err := s.Windows.Prompt(window, prompt); err != nil {
		s.mu.Lock()
		s.setSent(id, pr.URL, false)
		s.mu.Unlock()
		return t.Name, err
	}
	// Signals shows it sent.
	s.Changes.Notify()
	// The user sent what a waiting instruction would.
	return t.Name, s.Store.DropInstructions(context.WithoutCancel(ctx), pr.URL, instructionKinds(settings.EventReviewThreads)...)
}

// setSent marks the comments on track id's PR at url sent, or not. The
// caller holds s.mu.
func (s *Service) setSent(id, url string, sent bool) {
	c := s.comments[id][url]
	c.Sent = sent
	s.comments[id][url] = c
}
