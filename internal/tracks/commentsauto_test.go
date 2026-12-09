package tracks

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/internal/actions"
	"github.com/bluegardenproject/tracks/internal/mergeplan"
	"github.com/bluegardenproject/tracks/internal/remarks"
	"github.com/bluegardenproject/tracks/internal/settings"
	"github.com/bluegardenproject/tracks/internal/track"
)

// commentsFixture is a Work track with PR 1 and a poll that reads what
// the test sets in gh, counting after each: count(threads, said...).
func commentsFixture(t *testing.T) (f *fixture, id, url string, gh *fakeGitHub, count func(int, ...remarks.Remark)) {
	t.Helper()
	ctx := context.Background()
	f = newFixture(t)
	gh = &fakeGitHub{}
	f.svc.GitHub = gh
	work, err := f.svc.Create(ctx, Request{Kind: track.Work, Repos: []string{"api"}, Prompt: "Fix"}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	id, url = work.Track.ID, "https://github.com/acme/api/pull/1"
	if err := f.svc.SeePRs(ctx, id, []string{url}); err != nil {
		t.Fatal(err)
	}
	count = func(threads int, said ...remarks.Remark) {
		t.Helper()
		gh.threads = map[string]int{url: threads}
		gh.remarks = map[string][]remarks.Remark{url: said}
		if err := f.svc.PollPRs(ctx); err != nil {
			t.Fatal(err)
		}
		if err := f.svc.CountComments(ctx); err != nil {
			t.Fatal(err)
		}
	}
	return f, id, url, gh, count
}

func said(author string, minute int) remarks.Remark {
	return remarks.Remark{Author: author, At: time.Date(2026, 12, 9, 10, minute, 0, 0, time.UTC)}
}

func answered(author string, minute int) remarks.Remark {
	r := said(author, minute)
	r.Own = true
	return r
}

// Top-level comments and review bodies of others count with the
// threads, until the author has the last word, and status bots'
// don't.
func TestTopLevelCommentsWaitForAnAnswer(t *testing.T) {
	ctx := context.Background()
	f, id, _, _, count := commentsFixture(t)
	f.svc.Settings = func() (settings.Settings, error) {
		return settings.Settings{GitHub: settings.GitHub{
			ReviewThreads:    settings.PolicyMain,
			IgnoreCommenters: []string{"acme-preview"},
		}}, nil
	}
	signals := func() string {
		t.Helper()
		sig, err := f.svc.Signals(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if len(sig.PRs) == 0 {
			return ""
		}
		return sig.PRs[0].Action
	}
	one := "1 comment on PR acme/api#1 waits for an answer."

	count(0)
	count(0, said("alice", 1))
	if got, want := githubEvents(t, f, id), []string{one}; !slices.Equal(got, want) || signals() != "solve 1 comment" {
		t.Fatalf("after a person's comment: events %q, button %q; want %q and one to solve", got, signals(), want)
	}

	count(0, said("alice", 1), said("github-actions", 2), said("acme-preview", 3), said("codecov", 4))
	if got := githubEvents(t, f, id); len(got) != 1 || signals() != "solve 1 comment" {
		t.Errorf("after status bots' comments: events %q, button %q; want nothing more, the built-in ones and the user's left out", got, signals())
	}

	three := "3 comments on PR acme/api#1 wait for an answer, 2 of them new."
	count(1, said("alice", 1), said("bob", 5))
	if got, want := githubEvents(t, f, id), []string{one, three}; !slices.Equal(got, want) || signals() != "solve 3 comments" {
		t.Errorf("a thread, and two comments: events %q, button %q; want %q and three to solve", got, signals(), want)
	}

	count(0, said("alice", 1), said("bob", 5), answered("me", 6))
	if got := githubEvents(t, f, id); len(got) != 2 || signals() != "" {
		t.Errorf("after the author's answer: events %q, button %q; want none more, and no button", got, signals())
	}
	count(0, said("alice", 1), said("bob", 5), answered("me", 6), said("carol", 7))
	if got := githubEvents(t, f, id); len(got) != 3 || got[2] != one || signals() != "solve 1 comment" {
		t.Errorf("a comment after the answer: events %q, button %q; want a new event", got, signals())
	}
}

// What the agent does about the comments doesn't make new ones: its
// replies and its pushes, and a comment answered once isn't sent again.
func TestAnsweredCommentsAreNotSentAgain(t *testing.T) {
	ctx := context.Background()
	f, id, url, gh, count := commentsFixture(t)
	count(0)
	count(0, said("alice", 1))
	work, _ := actions.SideThreads("claude", "acme/api#1", url, 1, false, false, mergeplan.UpdateMerge)
	if got := waitingFor(t, f, id); len(got) != 1 || got[0] != "review_threads: "+work {
		t.Fatalf("waiting for the track: %q; want the instruction for the comment", got)
	}
	if got := fromGitHub(t, f, id); len(got) != 1 || !strings.HasPrefix(got[0], "notice: ") {
		t.Errorf("@github's messages %q; want a notice only, the instruction waking the agent", got)
	}

	// Its reply, then a fixup push, as the next polls read them.
	count(0, said("alice", 1), answered("me", 2))
	if got := waitingFor(t, f, id); len(got) != 0 {
		t.Errorf("still waiting after the reply: %q; want the instruction dropped", got)
	}
	gh.health = map[string]track.Health{url: {Base: "main", Head: "fixup1234567", Mergeable: track.MergeClean, Checks: track.ChecksPending}}
	count(0, said("alice", 1), answered("me", 2))
	gh.health[url] = track.Health{Base: "main", Head: "fixup7654321", Mergeable: track.MergeClean, Checks: track.ChecksPassing}
	count(0, said("alice", 1), answered("me", 2))

	if got := waitingFor(t, f, id); len(got) != 0 {
		t.Errorf("after the reply and two pushes: %q; want nothing sent again", got)
	}
	var about []string
	for _, m := range fromGitHub(t, f, id) {
		if strings.Contains(m, " on PR acme/api#1 wait") {
			about = append(about, m)
		}
	}
	if len(about) != 1 {
		t.Errorf("@github's messages about comments %q; want the one notice, a push saying nothing new", about)
	}
	sig, err := f.svc.Signals(ctx, id)
	if err != nil || len(sig.PRs) != 0 {
		t.Errorf("Signals shows %+v, %v; want no button for answered comments", sig.PRs, err)
	}
}

// A track that ends has no use for the instruction about comments that
// waited for its agent.
func TestEndingATrackDropsItsCommentInstructions(t *testing.T) {
	ctx := context.Background()
	f, id, _, _, count := commentsFixture(t)
	count(0)
	count(0, said("alice", 1))
	if got := waitingFor(t, f, id); len(got) != 1 {
		t.Fatalf("waiting for the track: %q; want the instruction", got)
	}
	if err := f.svc.Report(ctx, id, track.Ended); err != nil {
		t.Fatal(err)
	}
	if got := waitingFor(t, f, id); len(got) != 0 {
		t.Errorf("waiting for the ended track: %q; want nothing", got)
	}
}

// A track with no main track to decide hears new comments on its own PR
// itself: under the auto policy Tracks has its agent work through them.
func TestTracksWithoutAMainTrackWorkThroughComments(t *testing.T) {
	ctx := context.Background()
	f, main, st := sideFixture(t)
	pr, _ := track.ParsePR("https://github.com/acme/api/pull/231")
	threads := ghEvent{Kind: settings.EventReviewThreads, PR: pr, Threads: 3, Body: "3 comments on PR acme/api#231 wait for an answer."}
	ci := ghEvent{Kind: settings.EventCIFailed, PR: pr, Body: "CI failed on PR acme/api#231 at 0123456: lint."}
	on, off := true, false
	own := func(ask, report bool) string {
		s, _ := actions.SideThreads("claude", "acme/api#231", pr.URL, 3, ask, report, mergeplan.UpdateCheck)
		return "review_threads: " + s
	}
	notice := "notice: " + threads.Body + " Tracks tells your agent to handle it, once it's free."
	event := "event: " + threads.Body

	withSettings := func(g settings.GitHub) {
		f.svc.Settings = func() (settings.Settings, error) { return settings.Settings{GitHub: g}, nil }
	}
	// Each case starts with nothing waiting, but the one that tests what
	// waits being dropped.
	keep := false
	heard := func(tr track.Track, e ghEvent) (relayed, waiting []string) {
		t.Helper()
		before := len(fromGitHub(t, f, tr.ID))
		for _, kind := range eventKinds {
			if keep {
				break
			}
			if err := f.store.DropInstructions(ctx, pr.URL, instructionKinds(kind)...); err != nil {
				t.Fatal(err)
			}
		}
		if err := f.svc.githubEvent(ctx, tr, e); err != nil {
			t.Fatal(err)
		}
		return fromGitHub(t, f, tr.ID)[before:], waitingFor(t, f, tr.ID)
	}
	check := func(what string, relayed, waiting, wantRelayed, wantWaiting []string) {
		t.Helper()
		if !slices.Equal(relayed, wantRelayed) || !slices.Equal(waiting, wantWaiting) {
			t.Errorf("%s: relay %q, waiting %q; want %q and %q", what, relayed, waiting, wantRelayed, wantWaiting)
		}
	}

	r, w := heard(main, threads)
	check("a main track's own PR, by default", r, w, []string{notice}, []string{own(false, false)})

	withSettings(settings.GitHub{AskBeforeHumanReplies: &on})
	r, w = heard(main, threads)
	check("asking before replying to people", r, w, []string{notice}, []string{own(true, false)})

	withSettings(settings.GitHub{AskBeforeHumanReplies: &off, ReviewThreads: settings.PolicyAuto})
	r, w = heard(main, ci)
	check("other events", r, w, []string{"event: " + ci.Body}, nil)

	attached := threads
	attached.PR.Role = track.PRAttached
	r, w = heard(main, attached)
	check("a PR it only watches", r, w, []string{event}, nil)

	for _, p := range []settings.Policy{settings.PolicyMain, settings.PolicyAsk} {
		withSettings(settings.GitHub{ReviewThreads: p})
		r, w = heard(main, threads)
		check("policy "+string(p)+", with no main track to decide or ask", r, w, []string{event}, nil)
	}

	f.svc.Settings = func() (settings.Settings, error) { return settings.Settings{}, errors.New("yaml: line 3: bad") }
	r, w = heard(main, threads)
	check("a settings.yaml that doesn't read", r, w, []string{event}, nil)
	f.svc.Settings = nil

	// What waited under the auto policy gives way to the policy now.
	r, w = heard(main, threads)
	check("auto again", r, w, []string{notice}, []string{own(false, false)})
	keep = true
	withSettings(settings.GitHub{ReviewThreads: settings.PolicyMain})
	r, w = heard(main, threads)
	check("after the policy changed to main", r, w, []string{event}, nil)
	keep = false
	f.svc.Settings = nil

	// A side track whose main track ended, with no one to report to.
	if err := f.store.SetState(ctx, main.ID, main.State.Apply(track.Ended, f.svc.now())); err != nil {
		t.Fatal(err)
	}
	r, w = heard(st, threads)
	check("a side track whose main track ended", r, w, []string{notice}, []string{own(false, false)})

	if err := f.store.SetState(ctx, st.ID, st.State.Apply(track.Ended, f.svc.now())); err != nil {
		t.Fatal(err)
	}
	ended, err := f.store.Track(ctx, st.ID)
	if err != nil {
		t.Fatal(err)
	}
	r, w = heard(ended, threads)
	check("an ended side track with no main track", r, w, nil, nil)
}

// A side track's main track is told, and the side track's agent reports
// to it, for each policy.
func TestSideTracksThreadsFollowThePolicy(t *testing.T) {
	ctx := context.Background()
	pr, _ := track.ParsePR("https://github.com/acme/api/pull/231")
	e := ghEvent{Kind: settings.EventReviewThreads, PR: pr, Threads: 2, Body: "2 comments on PR acme/api#231 wait for an answer."}
	for _, tc := range []struct {
		policy    settings.Policy
		kind      string
		sideWaits bool
		mainAsked bool
	}{
		{settings.PolicyAuto, "notice", true, false},
		{settings.PolicyMain, "event", false, false},
		{settings.PolicyAsk, "notice", false, true},
	} {
		t.Run(string(tc.policy), func(t *testing.T) {
			f, main, st := sideFixture(t)
			f.svc.Settings = func() (settings.Settings, error) {
				return settings.Settings{GitHub: settings.GitHub{ReviewThreads: tc.policy}}, nil
			}
			if err := f.svc.githubEvent(ctx, st, e); err != nil {
				t.Fatal(err)
			}
			if got := fromGitHub(t, f, main.ID); len(got) != 1 || !strings.HasPrefix(got[0], tc.kind+": ") {
				t.Errorf("the main track's relay: %q; want one %s", got, tc.kind)
			}
			if got := fromGitHub(t, f, st.ID); len(got) != 0 {
				t.Errorf("the side track heard the facts itself: %q", got)
			}
			work, _ := actions.SideThreads("claude", "acme/api#231", pr.URL, 2, false, true, mergeplan.UpdateCheck)
			got := waitingFor(t, f, st.ID)
			switch {
			case tc.sideWaits && !slices.Equal(got, []string{"review_threads: " + work}):
				t.Errorf("waiting for the side track: %q; want the instruction, ending in its report to the main track", got)
			case !tc.sideWaits && len(got) != 0:
				t.Errorf("waiting for the side track: %q; want nothing", got)
			}
			if got := waitingFor(t, f, main.ID); tc.mainAsked != (len(got) == 1) {
				t.Errorf("waiting for the main track: %q; want a question for the user: %v", got, tc.mainAsked)
			}
		})
	}
}
