package tracks

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/bluegardenproject/tracks/internal/actions"
	"github.com/bluegardenproject/tracks/internal/mergeplan"
	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/settings"
	"github.com/bluegardenproject/tracks/internal/side"
	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/track"
)

// askKind is the kind of an instruction asking a main track's agent to
// ask the user about an event of kind, as the "ask me" policy says.
func askKind(kind string) string { return "ask:" + kind }

// instructionKinds are the kinds of instruction about events of kind.
func instructionKinds(kind string) []string { return []string{kind, askKind(kind)} }

// eventKinds are the events a policy is set for; eventWords name them.
var (
	eventKinds = []string{settings.EventConflicts, settings.EventCIFailed, settings.EventReviewThreads}
	eventWords = map[string]string{
		settings.EventConflicts:     "conflicts",
		settings.EventCIFailed:      "a CI failure",
		settings.EventReviewThreads: "comments",
		instructionRestack:          "a restack",
	}
)

// githubEvent tells of e, on a PR of t, a Work track: open, or a side
// track that ended with its PR still open. A track that isn't a side
// track hears it itself (see tellOwn). A side track's events go to its
// main track, which keeps track of the work, and the side track hears
// only what its main track's policy has Tracks tell it: an agent told a
// fact acts on it, so it would act before the main track decided (see
// docs/design/trains.md, "Side tracks and GitHub's events").
func (s *Service) githubEvent(ctx context.Context, t track.Track, e ghEvent) error {
	// Under Report's lock, read again: a track ending meanwhile hands its
	// instructions over or drops them, and none may be queued after.
	s.reporting.Lock()
	defer s.reporting.Unlock()
	now, err := s.Store.Track(ctx, t.ID)
	switch {
	case errors.Is(err, store.ErrNotFound):
		// Derailed meanwhile.
		return nil
	case err != nil:
		return err
	}
	t = now
	if e.PR.Attached() || !side.Is(t) {
		return s.tellOwn(ctx, t, e)
	}
	// What waits about an earlier event of its kind, under the policy
	// then, gives way to what this one's says now.
	if err := s.Store.DropInstructions(ctx, e.PR.URL, instructionKinds(e.Kind)...); err != nil {
		return err
	}
	if e.Kind == settings.EventConflicts {
		// A merge below retargets the PR, which GitHub then reports
		// conflicting: the waiting restack solves that.
		if waits, err := s.restackWaits(ctx, t.ID, e.PR.Repo); err != nil || waits {
			return err
		}
	}
	main, err := s.Store.Track(ctx, t.Parent)
	switch {
	case errors.Is(err, store.ErrNotFound) || err == nil && !main.Open():
		// No main track to decide: an open side track hears it, as any
		// track.
		return s.tellOwn(ctx, t, e)
	case err != nil:
		return err
	}
	name := gitHubText(cmp.Or(t.Title, t.Name))
	named := fmt.Sprintf("@%s, side track %s: %s", t.Side, name, e.Body)
	gh, err := s.githubSettings()
	policy := gh.Policy(e.Kind)
	if err != nil {
		// A settings.yaml that doesn't read, as one edited by hand
		// may: nothing acts on its own, the main track decides.
		policy = settings.PolicyMain
	}
	if !t.Open() {
		// No agent to tell or to ask about: its main track decides.
		policy = settings.PolicyMain
	}
	switch policy {
	case settings.PolicyAuto:
		body, ok := sideInstruction(t, e, gh.AsksBeforeHumanReplies(), true, s.branchUpdate(e.PR.Repo))
		if !ok {
			break
		}
		if err := s.instruct(ctx, t.ID, e.Kind, e.PR.URL, body); err != nil {
			return err
		}
		return s.postGitHub(ctx, main.ID, named+" Tracks tells it to handle it, once its agent is free.", relay.Notice, e.PR.URL)
	case settings.PolicyAsk:
		if err := s.instruct(ctx, main.ID, askKind(e.Kind), e.PR.URL, actions.AskMain(t.Side, name, e.Body)); err != nil {
			return err
		}
		return s.postGitHub(ctx, main.ID, named+" Tracks asks the user through this track, once its agent is free.", relay.Notice, e.PR.URL)
	}
	// The main track decides: the event wakes its agent.
	return s.postGitHub(ctx, main.ID, named, relay.Event, e.PR.URL)
}

// tellOwn tells open track t of e, on a PR it has no main track to
// decide about: a track that isn't a side track, a side track whose main
// track is gone, or a PR it only watches. Its agent hears it as an event,
// which wakes it and which it decides on itself. Comments on its own PR
// are the exception under the auto policy: Tracks types it the
// instruction to work through them, once its agent is free (a side track
// would have its main track told, and reports to it), and the event is a
// notice, which wakes no one a second time. The other policies keep the
// event: there's no main track to decide or to ask the user.
func (s *Service) tellOwn(ctx context.Context, t track.Track, e ghEvent) error {
	if !t.Open() {
		return nil
	}
	if e.Kind == settings.EventReviewThreads && !e.PR.Attached() {
		// What waits about an earlier count, under the policy then, gives
		// way to what this one's says now.
		if err := s.Store.DropInstructions(ctx, e.PR.URL, instructionKinds(e.Kind)...); err != nil {
			return err
		}
		if gh, err := s.githubSettings(); err == nil && gh.Policy(e.Kind) == settings.PolicyAuto {
			if body, ok := sideInstruction(t, e, gh.AsksBeforeHumanReplies(), false, s.branchUpdate(e.PR.Repo)); ok {
				if err := s.instruct(ctx, t.ID, e.Kind, e.PR.URL, body); err != nil {
					return err
				}
				return s.postGitHub(ctx, t.ID, e.Body+" Tracks tells your agent to handle it, once it's free.", relay.Notice, e.PR.URL)
			}
		}
	}
	return s.postGitHub(ctx, t.ID, e.Body, relay.Event, e.PR.URL)
}

// dropOwnComments drops the instructions about comments that still wait
// for track t's agent, which has ended: resumed, it would be told of
// comments that may have been answered since. The next count that rises
// tells it of new ones.
func (s *Service) dropOwnComments(ctx context.Context, t track.Track) error {
	waiting, err := s.Store.WaitingInstructions(ctx)
	if err != nil {
		return err
	}
	for _, in := range waiting {
		if in.TrackID == t.ID && in.Kind == settings.EventReviewThreads {
			if err := s.Store.DropInstruction(ctx, in.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// githubSettings is Settings → GitHub as the user set it.
func (s *Service) githubSettings() (settings.GitHub, error) {
	if s.Settings == nil {
		return settings.GitHub{}, nil
	}
	set, err := s.Settings()
	return set.GitHub, err
}

// asksBeforeHumanReplies is whether the PR comments flow asks the user
// before it replies to a person: yes too when settings.yaml doesn't
// read.
func (s *Service) asksBeforeHumanReplies() bool {
	g, err := s.githubSettings()
	return err != nil || g.AsksBeforeHumanReplies()
}

// sideInstruction is what Tracks types into track t's agent for e, ask
// as actions.Prompt's; report says t has a main track to report the
// comments' outcome to. False for an event it has no prompt for.
func sideInstruction(t track.Track, e ghEvent, ask, report bool, update mergeplan.Update) (string, bool) {
	pr := fmt.Sprintf("%s#%d", e.PR.Repo, e.PR.Number)
	h := e.PR.Health
	switch e.Kind {
	case settings.EventConflicts:
		return actions.SideConflicts(pr, baseOf(e.PR), update), true
	case settings.EventCIFailed:
		head := "its head"
		if len(h.Head) >= 7 {
			head = gitHubText(h.Head[:7])
		}
		return actions.SideCIFailed(pr, head, failing(h.Failing)), true
	case settings.EventReviewThreads:
		return actions.SideThreads(t.Engine, pr, e.PR.URL, e.Threads, ask, report, update)
	}
	return "", false
}

// instruct queues body for track id's agent, typed once it's free.
func (s *Service) instruct(ctx context.Context, id, kind, pr, body string) error {
	return s.Store.AddInstruction(ctx, store.Instruction{TrackID: id, Kind: kind, PR: pr, Body: body, CreatedAt: s.now()})
}

// dropDone drops the waiting instructions about pr that its state, as
// the poll read it, has made moot: all of them once it's merged or
// closed, conflicts' once it merges cleanly, a CI failure's once its
// checks don't fail.
func (s *Service) dropDone(ctx context.Context, pr track.PR) error {
	return s.dropDoneKeeping(ctx, pr, false)
}

// dropDoneKeeping is dropDone, leaving the comments' instructions of a
// settled PR when keepThreads says its side track is held open for them.
func (s *Service) dropDoneKeeping(ctx context.Context, pr track.PR, keepThreads bool) error {
	var kinds []string
	switch h := pr.Health; {
	case pr.State.Settled():
		for _, k := range eventKinds {
			if k != settings.EventReviewThreads || !keepThreads {
				kinds = append(kinds, instructionKinds(k)...)
			}
		}
	default:
		if h.Mergeable == track.MergeClean {
			kinds = append(kinds, instructionKinds(settings.EventConflicts)...)
		}
		if h.Checks != track.ChecksFailing {
			kinds = append(kinds, instructionKinds(settings.EventCIFailed)...)
		}
	}
	return s.Store.DropInstructions(ctx, pr.URL, kinds...)
}

// sideEnded hands what waited for side track t, which ended, to its main
// track: the instructions Tracks hadn't typed into its agent yet, and
// the main track's questions to the user about its PRs, which it can no
// longer act on. Each is dropped, and its main track hears of it as an
// event, to decide.
func (s *Service) sideEnded(ctx context.Context, t track.Track) error {
	waiting, err := s.Store.WaitingInstructions(ctx)
	if err != nil {
		return err
	}
	prs := map[string]bool{}
	for _, pr := range t.PRs {
		if !pr.Attached() {
			prs[pr.URL] = true
		}
	}
	name := gitHubText(cmp.Or(t.Title, t.Name))
	for _, in := range waiting {
		mine := in.TrackID == t.ID
		asked := in.TrackID == t.Parent && strings.HasPrefix(in.Kind, askKind("")) && prs[in.PR]
		if !mine && !asked {
			continue
		}
		if below, ok := track.ParsePR(in.PR); ok && mine && in.Kind == instructionRestack && settledIn(t, below.Repo) {
			// Moot already: its own PRs there settled.
			if err := s.Store.DropInstruction(ctx, in.ID); err != nil {
				return err
			}
			continue
		}
		// Its own only: a sibling's of the same kind and PR, a restack
		// after the same merge, stays.
		if err := s.Store.DropInstruction(ctx, in.ID); err != nil {
			return err
		}
		about := in.PR
		if pr, ok := track.ParsePR(in.PR); ok {
			about = prName(pr)
		}
		kind := eventWords[strings.TrimPrefix(in.Kind, askKind(""))]
		body := fmt.Sprintf("@%s, side track %s, ended before Tracks' word about %s on %s went out: you decide.", t.Side, name, kind, about)
		if err := s.postGitHub(ctx, t.Parent, body, relay.Event, in.PR); err != nil {
			return err
		}
	}
	return nil
}
