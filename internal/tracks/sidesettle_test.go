package tracks

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/remarks"
	"github.com/bluegardenproject/tracks/internal/settings"
	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/trackwin"
)

func sideHolds(t *testing.T, f *fixture) []store.SideHold {
	t.Helper()
	holds, err := f.store.SideHolds(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return holds
}

func relayFrom(t *testing.T, f *fixture, id string, from string) []string {
	t.Helper()
	log, err := f.store.RelayLog(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, m := range log {
		if m.From == from {
			out = append(out, string(m.Kind)+": "+m.Body)
		}
	}
	return out
}

// A merge with review threads still open leaves the side track open, and
// the poll goes on asking about the merged PR: once the threads are
// answered the side track ends, and the main track hears it.
func TestAMergeWithOpenThreadsKeepsTheSideTrackOpen(t *testing.T) {
	ctx := context.Background()
	f, main, st, gh, pr := sidePRFixture(t)
	gh.threads = map[string]int{pr.URL: 5}
	merge(gh, st.Repos[0].Branch, pr)
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	named := "@" + st.Side + ", side track relay-store: "
	held := "event: " + named + "PR acme/api#231 was merged into main. Tracks left the side track open: 5 review threads or comments still wait for an answer on #231."
	if got := fromGitHub(t, f, main.ID); len(got) != 1 || got[0] != held {
		t.Errorf("the main track's relay: %q; want only\n%s", got, held)
	}
	if now, _ := f.store.Track(ctx, st.ID); !now.Open() {
		t.Fatal("the side track ended with 5 threads open")
	}
	if got := sideHolds(t, f); len(got) != 1 || got[0] != (store.SideHold{Track: st.ID, URL: pr.URL, Told: true}) {
		t.Errorf("holds %+v; want the merged PR, told", got)
	}

	// The threads still count on the merged PR, and reach its side track.
	now, _ := f.store.Track(ctx, st.ID)
	if got := f.svc.polledThreads(now); got[pr.URL] != 5 {
		t.Errorf("counted threads %v; want 5 on the merged PR", got)
	}

	gh.asked = nil
	gh.threads[pr.URL] = 2
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(gh.asked, "view "+pr.URL) {
		t.Errorf("asked %q; want the merged PR, held, by its link", gh.asked)
	}
	if got := fromGitHub(t, f, main.ID); len(got) != 1 {
		t.Errorf("the main track's relay: %q; want nothing new while threads wait", got)
	}
	if now, _ := f.store.Track(ctx, st.ID); !now.Open() {
		t.Fatal("the side track ended with 2 threads open")
	}

	gh.threads[pr.URL] = 0
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	ended := "event: " + named + "no review threads or comments wait for an answer on PR acme/api#231 any more. Tracks ended the side track."
	if got := fromGitHub(t, f, main.ID); len(got) != 2 || got[1] != ended {
		t.Errorf("the main track's relay: %q; want then\n%s", got, ended)
	}
	if now, _ := f.store.Track(ctx, st.ID); now.Open() {
		t.Error("the side track is open with its threads answered")
	}
	if got := sideHolds(t, f); len(got) != 0 {
		t.Errorf("holds %+v after it ended", got)
	}

	gh.asked = nil
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(gh.asked, "view "+pr.URL) || len(fromGitHub(t, f, main.ID)) != 2 {
		t.Errorf("asked %q, relay %q; want the ended side track left alone", gh.asked, fromGitHub(t, f, main.ID))
	}
}

// Comments that wait only as top-level ones hold it too, as the poll
// counts what waits on a PR.
func TestAMergeCountsWhatTheSideTrackIsTold(t *testing.T) {
	ctx := context.Background()
	f, main, st, gh, pr := sidePRFixture(t)
	gh.remarks = map[string][]remarks.Remark{pr.URL: {{Author: "bob", At: f.svc.now()}}}
	merge(gh, st.Repos[0].Branch, pr)
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	want := "event: @" + st.Side + ", side track relay-store: PR acme/api#231 was merged into main. Tracks left the side track open: 1 review thread or comment still waits for an answer on #231."
	if got := fromGitHub(t, f, main.ID); len(got) != 1 || got[0] != want {
		t.Errorf("the main track's relay: %q; want\n%s", got, want)
	}
}

func TestAHeldSideTrackEndedByHandForgetsItsHold(t *testing.T) {
	ctx := context.Background()
	f, main, st, gh, pr := sidePRFixture(t)
	gh.threads = map[string]int{pr.URL: 3}
	merge(gh, st.Repos[0].Branch, pr)
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.EndSide(ctx, main.ID, st.Side); err != nil {
		t.Fatal(err)
	}
	gh.threads[pr.URL] = 0
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if got := sideHolds(t, f); len(got) != 0 {
		t.Errorf("holds %+v; want the ended side track's dropped", got)
	}
	if got := fromGitHub(t, f, main.ID); len(got) != 1 {
		t.Errorf("the main track's relay: %q; want only the merge", got)
	}
}

func TestOffMeansNoHold(t *testing.T) {
	ctx := context.Background()
	f, _, st, gh, pr := sidePRFixture(t)
	off := false
	f.svc.Settings = func() (settings.Settings, error) {
		return settings.Settings{GitHub: settings.GitHub{EndOnMerge: &off}}, nil
	}
	gh.threads = map[string]int{pr.URL: 3}
	merge(gh, st.Repos[0].Branch, pr)
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if got := sideHolds(t, f); len(got) != 0 {
		t.Errorf("holds %+v with the side track's end switched off", got)
	}
}

// A PR merged into the branch of a lower PR that merged already went
// nowhere: the side track stays open and the main track hears why.
func TestAPRMergedIntoADeadBranchIsNotMerged(t *testing.T) {
	ctx := context.Background()
	f, main, st, gh, pr := sidePRFixture(t)
	pr.Health.Base = "feat/x"
	gh.health[pr.URL] = pr.Health
	gh.defaultBranch = "main"
	gh.landed = map[string]bool{pr.URL: true}
	merge(gh, st.Repos[0].Branch, pr)
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	want := "event: @" + st.Side + ", side track relay-store: #231 merged into `feat/x`, which had already merged into main: " +
		"its changes are not on main and need a re-land. Tracks left the side track open."
	if got := fromGitHub(t, f, main.ID); len(got) != 1 || got[0] != want {
		t.Errorf("the main track's relay: %q; want only\n%s", got, want)
	}
	if now, _ := f.store.Track(ctx, st.ID); !now.Open() {
		t.Error("the side track ended on a merge that changed nothing on main")
	}
	if got := sideHolds(t, f); len(got) != 1 || got[0] != (store.SideHold{Track: st.ID, URL: pr.URL, Told: true, Dead: true}) {
		t.Errorf("holds %+v; want the PR, dead: it keeps the side track open", got)
	}
	gh.asked = nil
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(gh.asked, "view "+pr.URL) {
		t.Errorf("asked %q; want a dead hold not polled: nothing on it changes", gh.asked)
	}
}

// A PR merged into a lower PR's branch that is still on its way, as a
// fan-in, is merged all the same.
func TestAPRMergedIntoABranchOnItsWayEnds(t *testing.T) {
	ctx := context.Background()
	f, main, st, gh, pr := sidePRFixture(t)
	pr.Health.Base = "feat/x"
	gh.health[pr.URL] = pr.Health
	gh.defaultBranch = "main"
	merge(gh, st.Repos[0].Branch, pr)
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	want := "event: @" + st.Side + ", side track relay-store: PR acme/api#231 was merged into feat/x. Tracks ended the side track."
	if got := fromGitHub(t, f, main.ID); len(got) != 1 || got[0] != want {
		t.Errorf("the main track's relay: %q; want only\n%s", got, want)
	}
}

// Tracks restarts with a side track's PR merged meanwhile: the side
// track and its main track are reopened, and then the merge is decided
// on as if seen live, once.
func TestARestartDoesNotReviveASettledSideTrack(t *testing.T) {
	ctx := context.Background()
	f, main, st, gh, pr := sidePRFixture(t)
	f.windows.windows = slices.DeleteFunc(f.windows.windows, func(trackwin.Info) bool { return true })
	if names, err := f.svc.Interrupt(ctx); err != nil || len(names) != 2 {
		t.Fatalf("Interrupt = %q, %v; want both tracks", names, err)
	}
	merge(gh, st.Repos[0].Branch, pr)
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if got := fromGitHub(t, f, main.ID); len(got) != 0 {
		t.Errorf("the main track's relay: %q; want nothing while it's down", got)
	}
	if got := sideHolds(t, f); len(got) != 1 || got[0].Told {
		t.Errorf("holds %+v; want the merged PR, not told", got)
	}

	if _, err := f.svc.Reopen(ctx, func(string) {}); err != nil {
		t.Fatal(err)
	}
	if now, _ := f.store.Track(ctx, st.ID); !now.Open() {
		t.Fatal("the side track didn't reopen")
	}
	for range 2 {
		if err := f.svc.PollPRs(ctx); err != nil {
			t.Fatal(err)
		}
	}
	want := "event: @" + st.Side + ", side track relay-store: PR acme/api#231 was merged into main. Tracks ended the side track."
	if got := fromGitHub(t, f, main.ID); len(got) != 1 || got[0] != want {
		t.Errorf("the main track's relay: %q; want, once\n%s", got, want)
	}
	if now, _ := f.store.Track(ctx, st.ID); now.Open() {
		t.Error("the side track is open though its PR merged while Tracks was down")
	}
	if now, _ := f.store.Track(ctx, main.ID); !now.Open() {
		t.Error("the main track ended with it")
	}
	if got := sideHolds(t, f); len(got) != 0 {
		t.Errorf("holds %+v after the decision", got)
	}
}

// The restart's decision is the live one: threads still open keep the
// side track, a dead branch tells the main track.
func TestARestartDecidesAsALiveMergeWould(t *testing.T) {
	ctx := context.Background()
	f, main, st, gh, pr := sidePRFixture(t)
	f.windows.windows = slices.DeleteFunc(f.windows.windows, func(trackwin.Info) bool { return true })
	if _, err := f.svc.Interrupt(ctx); err != nil {
		t.Fatal(err)
	}
	gh.threads = map[string]int{pr.URL: 2}
	merge(gh, st.Repos[0].Branch, pr)
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Reopen(ctx, func(string) {}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	want := "event: @" + st.Side + ", side track relay-store: PR acme/api#231 was merged into main. Tracks left the side track open: 2 review threads or comments still wait for an answer on #231."
	if got := fromGitHub(t, f, main.ID); len(got) != 1 || got[0] != want {
		t.Errorf("the main track's relay: %q; want\n%s", got, want)
	}
	gh.threads[pr.URL] = 0
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if now, _ := f.store.Track(ctx, st.ID); now.Open() {
		t.Error("the side track is open with its threads answered")
	}
}

// A closed PR isn't a merge: the main track hears of it once, after a
// restart too, and the side track runs on.
func TestARestartTellsOfAPRClosedMeanwhile(t *testing.T) {
	ctx := context.Background()
	f, main, st, gh, pr := sidePRFixture(t)
	f.windows.windows = slices.DeleteFunc(f.windows.windows, func(trackwin.Info) bool { return true })
	if _, err := f.svc.Interrupt(ctx); err != nil {
		t.Fatal(err)
	}
	closed := pr
	closed.State = track.PRClosed
	gh.branches[st.Repos[0].Branch] = []track.PR{closed}
	gh.states = map[string]track.PRState{pr.URL: track.PRClosed}
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Reopen(ctx, func(string) {}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := f.svc.PollPRs(ctx); err != nil {
			t.Fatal(err)
		}
	}
	want := "event: @" + st.Side + ", side track relay-store: PR acme/api#231 was closed without merging."
	if got := fromGitHub(t, f, main.ID); len(got) != 1 || got[0] != want {
		t.Errorf("the main track's relay: %q; want, once\n%s", got, want)
	}
	if now, _ := f.store.Track(ctx, st.ID); !now.Open() {
		t.Error("a closed PR ended its side track")
	}
}

// Comments answered on one merged PR hold nothing: when the side track's
// other PR merges, it ends as a merge does, with one event.
func TestAnsweredCommentsOnAnEarlierPRHoldNothing(t *testing.T) {
	ctx := context.Background()
	f, main, st, gh, first := sidePRFixture(t)
	branch := st.Repos[0].Branch
	second, _ := track.ParsePR("https://github.com/acme/api/pull/232")
	second.State = track.PROpen
	second.Health = track.Health{Base: "main", Head: "0123456789", HeadBranch: branch, Mergeable: track.MergeClean}
	gh.branches[branch] = []track.PR{first, second}
	gh.health[second.URL] = second.Health
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}

	merged := first
	merged.State = track.PRMerged
	gh.branches[branch] = []track.PR{merged, second}
	gh.states = map[string]track.PRState{first.URL: track.PRMerged}
	gh.threads = map[string]int{first.URL: 3}
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	named := "@" + st.Side + ", side track relay-store: "
	held := "event: " + named + "PR acme/api#231 was merged into main. Tracks left the side track open: its PR #232 is still open; 3 review threads or comments still wait for an answer on #231."
	if got := fromGitHub(t, f, main.ID); len(got) != 1 || got[0] != held {
		t.Fatalf("the main track's relay: %q; want\n%s", got, held)
	}

	gh.threads[first.URL] = 0
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if got := sideHolds(t, f); len(got) != 0 {
		t.Errorf("holds %+v; want the answered one dropped", got)
	}

	mergedSecond := second
	mergedSecond.State = track.PRMerged
	gh.branches[branch] = []track.PR{merged, mergedSecond}
	gh.states[second.URL] = track.PRMerged
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	want := "event: " + named + "PR acme/api#232 was merged into main. Tracks ended the side track."
	if got := fromGitHub(t, f, main.ID); len(got) != 2 || got[1] != want {
		t.Errorf("the main track's relay: %q; want then\n%s", got, want)
	}
	if now, _ := f.store.Track(ctx, st.ID); now.Open() {
		t.Error("the side track is open with both PRs merged and nothing waiting")
	}
}

// A side track whose window alone closed with Tracks, its main track
// open, is told of its merge once: when it runs again.
func TestAnInterruptedSideTracksMergeIsToldOnce(t *testing.T) {
	ctx := context.Background()
	f, main, st, gh, pr := sidePRFixture(t)
	f.windows.windows = slices.DeleteFunc(f.windows.windows, func(in trackwin.Info) bool { return in.Track == st.ID })
	if names, err := f.svc.Interrupt(ctx); err != nil || len(names) != 1 {
		t.Fatalf("Interrupt = %q, %v; want the side track alone", names, err)
	}
	merge(gh, st.Repos[0].Branch, pr)
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if got := fromGitHub(t, f, main.ID); len(got) != 0 {
		t.Errorf("the main track's relay: %q; want nothing until the side track runs again", got)
	}
	if _, err := f.svc.Reopen(ctx, func(string) {}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := f.svc.PollPRs(ctx); err != nil {
			t.Fatal(err)
		}
	}
	want := "event: @" + st.Side + ", side track relay-store: PR acme/api#231 was merged into main. Tracks ended the side track."
	if got := fromGitHub(t, f, main.ID); len(got) != 1 || got[0] != want {
		t.Errorf("the main track's relay: %q; want, once\n%s", got, want)
	}
}

// The instructions about comments on a merged PR a side track is held
// open for wait, poll after poll, until they're answered; for any other
// merged PR they're dropped, as the merge made them moot.
func TestAHeldPRsCommentInstructionsWait(t *testing.T) {
	ctx := context.Background()
	t.Run("held", func(t *testing.T) {
		f, main, st, gh, pr := sidePRFixture(t)
		if err := f.svc.instruct(ctx, st.ID, settings.EventReviewThreads, pr.URL, "threads"); err != nil {
			t.Fatal(err)
		}
		gh.threads = map[string]int{pr.URL: 3}
		merge(gh, st.Repos[0].Branch, pr)
		for range 2 {
			if err := f.svc.PollPRs(ctx); err != nil {
				t.Fatal(err)
			}
			if got := waitingFor(t, f, st.ID); len(got) != 1 {
				t.Fatalf("waiting for the side track: %q; want its comments' instruction kept", got)
			}
		}
		gh.threads[pr.URL] = 0
		if err := f.svc.PollPRs(ctx); err != nil {
			t.Fatal(err)
		}
		if got := waitingFor(t, f, st.ID); len(got) != 0 {
			t.Errorf("waiting for the side track: %q; want it dropped with the comments answered", got)
		}
		if got := fromGitHub(t, f, main.ID); len(got) != 2 {
			t.Errorf("the main track's relay: %q; want the merge and its end, not a word that went unsaid", got)
		}
	})
	t.Run("not held", func(t *testing.T) {
		f, main, st, gh, pr := sidePRFixture(t)
		if err := f.svc.instruct(ctx, st.ID, settings.EventReviewThreads, pr.URL, "threads"); err != nil {
			t.Fatal(err)
		}
		merge(gh, st.Repos[0].Branch, pr)
		if err := f.svc.PollPRs(ctx); err != nil {
			t.Fatal(err)
		}
		if got := waitingFor(t, f, st.ID); len(got) != 0 {
			t.Errorf("waiting for the side track: %q; want nothing after a merge with no comments", got)
		}
		if got := fromGitHub(t, f, main.ID); len(got) != 1 || strings.Contains(got[0], "went out") {
			t.Errorf("the main track's relay: %q; want the merge alone, not a word that went unsaid", got)
		}
	})
}

// Two PRs of a side track that merge in the same poll are decided on
// together: one that went nowhere keeps the side track open, whichever
// comes first.
func TestTwoPRsMergedInOnePollAreDecidedTogether(t *testing.T) {
	ctx := context.Background()
	f, main, st, gh, first := sidePRFixture(t)
	branch := st.Repos[0].Branch
	second, _ := track.ParsePR("https://github.com/acme/api/pull/232")
	second.State = track.PROpen
	second.Health = track.Health{Base: "main", Head: "0123456789", HeadBranch: branch, Mergeable: track.MergeClean}
	gh.branches[branch] = []track.PR{first, second}
	gh.health[second.URL] = second.Health
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}

	merged := first
	merged.State = track.PRMerged
	dead := second
	dead.State = track.PRMerged
	dead.Health.Base = "feat/x"
	gh.branches[branch] = []track.PR{merged, dead}
	gh.states = map[string]track.PRState{first.URL: track.PRMerged, second.URL: track.PRMerged}
	gh.defaultBranch = "main"
	gh.landed = map[string]bool{second.URL: true}
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	named := "@" + st.Side + ", side track relay-store: "
	want := []string{
		"event: " + named + "PR acme/api#231 was merged into main.",
		"event: " + named + "#232 merged into `feat/x`, which had already merged into main: its changes are not on main and need a re-land. Tracks left the side track open.",
	}
	if got := fromGitHub(t, f, main.ID); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the main track's relay:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if now, _ := f.store.Track(ctx, st.ID); !now.Open() {
		t.Error("the side track ended with a PR that went nowhere")
	}
}

// A side track with a PR still to tell its main track of, after a
// restart, doesn't end on another PR's merge before it's decided on.
func TestAMergeWaitsForARestartedSidesOtherPR(t *testing.T) {
	ctx := context.Background()
	f, main, st, gh, first := sidePRFixture(t)
	branch := st.Repos[0].Branch
	second, _ := track.ParsePR("https://github.com/acme/api/pull/232")
	second.State = track.PROpen
	second.Health = track.Health{Base: "main", Head: "0123456789", HeadBranch: branch, Mergeable: track.MergeClean}
	gh.branches[branch] = []track.PR{first, second}
	gh.health[second.URL] = second.Health
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	f.windows.windows = slices.DeleteFunc(f.windows.windows, func(trackwin.Info) bool { return true })
	if _, err := f.svc.Interrupt(ctx); err != nil {
		t.Fatal(err)
	}
	mergedSecond := second
	mergedSecond.State = track.PRMerged
	gh.branches[branch] = []track.PR{first, mergedSecond}
	gh.states = map[string]track.PRState{second.URL: track.PRMerged}
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Reopen(ctx, func(string) {}); err != nil {
		t.Fatal(err)
	}

	mergedFirst := first
	mergedFirst.State = track.PRMerged
	gh.branches[branch] = []track.PR{mergedFirst, mergedSecond}
	gh.states[first.URL] = track.PRMerged
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	named := "event: @" + st.Side + ", side track relay-store: "
	want := []string{named + "PR acme/api#231 was merged into main.", named + "PR acme/api#232 was merged into main. Tracks ended the side track."}
	if got := fromGitHub(t, f, main.ID); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the main track's relay:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if now, _ := f.store.Track(ctx, st.ID); now.Open() {
		t.Error("the side track is open with both PRs merged and decided on")
	}
	if got := sideHolds(t, f); len(got) != 0 {
		t.Errorf("holds %+v after the decision", got)
	}
}

// A closed PR left to tell of doesn't keep a side track from ending on
// another PR's merge; its own event is told all the same.
func TestAClosedPRDoesNotHoldAMergeBack(t *testing.T) {
	ctx := context.Background()
	f, main, st, gh, first := sidePRFixture(t)
	branch := st.Repos[0].Branch
	second, _ := track.ParsePR("https://github.com/acme/api/pull/232")
	second.State = track.PROpen
	second.Health = track.Health{Base: "main", Head: "0123456789", HeadBranch: branch, Mergeable: track.MergeClean}
	gh.branches[branch] = []track.PR{first, second}
	gh.health[second.URL] = second.Health
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	f.windows.windows = slices.DeleteFunc(f.windows.windows, func(trackwin.Info) bool { return true })
	if _, err := f.svc.Interrupt(ctx); err != nil {
		t.Fatal(err)
	}
	closed := second
	closed.State = track.PRClosed
	gh.branches[branch] = []track.PR{first, closed}
	gh.states = map[string]track.PRState{second.URL: track.PRClosed}
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Reopen(ctx, func(string) {}); err != nil {
		t.Fatal(err)
	}
	merged := first
	merged.State = track.PRMerged
	gh.branches[branch] = []track.PR{merged, closed}
	gh.states[first.URL] = track.PRMerged
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if now, _ := f.store.Track(ctx, st.ID); now.Open() {
		t.Error("the side track is open with one PR merged and the other closed")
	}
	named := "event: @" + st.Side + ", side track relay-store: "
	want := []string{named + "PR acme/api#231 was merged into main. Tracks ended the side track.", named + "PR acme/api#232 was closed without merging."}
	if got := fromGitHub(t, f, main.ID); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the main track's relay:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got := sideHolds(t, f); len(got) != 0 {
		t.Errorf("holds %+v after the decision", got)
	}
}

// A PR that merged into a branch that had landed keeps its side track
// open whatever else settles: the comments on another PR being answered
// ends nothing.
func TestADeadBranchMergeWinsOverAnotherHoldSettling(t *testing.T) {
	ctx := context.Background()
	f, main, st, gh, first := sidePRFixture(t)
	branch := st.Repos[0].Branch
	second, _ := track.ParsePR("https://github.com/acme/api/pull/232")
	second.State = track.PROpen
	second.Health = track.Health{Base: "main", Head: "0123456789", HeadBranch: branch, Mergeable: track.MergeClean}
	gh.branches[branch] = []track.PR{first, second}
	gh.health[second.URL] = second.Health
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}

	merged := first
	merged.State = track.PRMerged
	gh.branches[branch] = []track.PR{merged, second}
	gh.states = map[string]track.PRState{first.URL: track.PRMerged}
	gh.threads = map[string]int{first.URL: 2}
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}

	// The second PR merges into a dead branch, and in the same poll the
	// comments on the first are answered.
	dead := second
	dead.State = track.PRMerged
	dead.Health.Base = "feat/x"
	gh.branches[branch] = []track.PR{merged, dead}
	gh.states[second.URL] = track.PRMerged
	gh.defaultBranch = "main"
	gh.landed = map[string]bool{second.URL: true}
	gh.threads[first.URL] = 0
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := f.svc.PollPRs(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if now, _ := f.store.Track(ctx, st.ID); !now.Open() {
		t.Error("the side track ended with a PR that went nowhere")
	}
	got := fromGitHub(t, f, main.ID)
	if len(got) != 2 || !strings.Contains(got[1], "its changes are not on main and need a re-land. Tracks left the side track open.") {
		t.Errorf("the main track's relay: %q; want the merge held, then the dead branch, and no end", got)
	}
}
