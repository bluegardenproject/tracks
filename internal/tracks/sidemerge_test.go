package tracks

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/settings"
	"github.com/bluegardenproject/tracks/internal/track"
)

// sidePRFixture is sideFixture with the side track's PR, acme/api#231,
// open on its branch and announced by the main track's agent too, as
// its TRACKS_PR_URL= lines do, polled once.
func sidePRFixture(t *testing.T) (f *fixture, main, st track.Track, gh *fakeGitHub, pr track.PR) {
	t.Helper()
	ctx := context.Background()
	f, main, st = sideFixture(t)
	gh = &fakeGitHub{}
	f.svc.GitHub = gh
	pr, _ = track.ParsePR("https://github.com/acme/api/pull/231")
	pr.State = track.PROpen
	pr.Health = track.Health{Base: "main", Head: "0123456789", HeadBranch: st.Repos[0].Branch, Mergeable: track.MergeClean}
	gh.branches = map[string][]track.PR{st.Repos[0].Branch: {pr}}
	gh.health = map[string]track.Health{pr.URL: pr.Health}
	if err := f.svc.SeePRs(ctx, main.ID, []string{pr.URL}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	return f, main, st, gh, pr
}

// merge has GitHub report pr merged on its branch and by its link.
func merge(gh *fakeGitHub, branch string, pr track.PR) {
	pr.State = track.PRMerged
	gh.branches[branch] = []track.PR{pr}
	gh.states = map[string]track.PRState{pr.URL: track.PRMerged}
}

func TestASideTracksMergeIsOneMessage(t *testing.T) {
	ctx := context.Background()
	f, main, st, gh, pr := sidePRFixture(t)
	if now, _ := f.store.Track(ctx, main.ID); len(now.PRs) != 1 {
		t.Fatalf("the main track's PRs: %+v; want the side track's, announced", now.PRs)
	}
	merge(gh, st.Repos[0].Branch, pr)
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	want := "event: @" + st.Side + ", side track relay-store: PR acme/api#231 was merged into main. Tracks ended the side track."
	if got := fromGitHub(t, f, main.ID); len(got) != 1 || got[0] != want {
		t.Errorf("the main track's relay: %q; want only\n%s", got, want)
	}
	if got := fromGitHub(t, f, st.ID); len(got) != 0 {
		t.Errorf("the side track heard it: %q", got)
	}
	if now, err := f.store.Track(ctx, st.ID); err != nil || now.Open() {
		t.Errorf("the side track is open (%v): want it ended on merge", err)
	}
}

func TestASideTracksEventsAreOneMessageEach(t *testing.T) {
	ctx := context.Background()
	f, main, st, gh, pr := sidePRFixture(t)
	conflicting := pr.Health
	conflicting.Mergeable, conflicting.Checks, conflicting.Failing = track.MergeConflicts, track.ChecksFailing, []string{"lint"}
	pr.Health = conflicting
	gh.branches[st.Repos[0].Branch] = []track.PR{pr}
	gh.health[pr.URL] = conflicting
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	named := "notice: @" + st.Side + ", side track relay-store: "
	want := []string{
		named + "PR acme/api#231 has conflicts with main. Tracks tells it to handle it, once its agent is free.",
		named + "CI failed on PR acme/api#231 at 0123456: lint. Tracks tells it to handle it, once its agent is free.",
	}
	if got := fromGitHub(t, f, main.ID); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the main track's relay:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	// Review threads, counted on both tracks' copies: the first count
	// is no event, the second is the side track's alone.
	for _, n := range []int{1, 3} {
		for _, id := range []string{main.ID, st.ID} {
			now, err := f.store.Track(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if err := f.svc.threadsEvents(ctx, now, map[string]int{pr.URL: n}); err != nil {
				t.Fatal(err)
			}
		}
	}
	got := fromGitHub(t, f, main.ID)[len(want):]
	if threads := "notice: @" + st.Side + ", side track relay-store: 3 comments on PR acme/api#231 wait for an answer, 2 of them new. Tracks tells it to handle it, once its agent is free."; len(got) != 1 || got[0] != threads {
		t.Errorf("after review threads, the main track's relay adds %q; want only\n%s", got, threads)
	}

	closed := pr
	closed.State = track.PRClosed
	gh.branches[st.Repos[0].Branch] = []track.PR{closed}
	gh.states = map[string]track.PRState{pr.URL: track.PRClosed}
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	got = fromGitHub(t, f, main.ID)[len(want)+1:]
	if closedWant := "event: @" + st.Side + ", side track relay-store: PR acme/api#231 was closed without merging."; len(got) != 1 || got[0] != closedWant {
		t.Errorf("after closing, the main track's relay adds %q; want only\n%s", got, closedWant)
	}
	if now, _ := f.store.Track(ctx, st.ID); !now.Open() {
		t.Error("a closed PR ended its side track: only a merge does")
	}
}

// A track's own PR, not its side tracks', still tells it, plainly.
func TestAMainTracksOwnPRTellsIt(t *testing.T) {
	ctx := context.Background()
	f, main, _, gh, _ := sidePRFixture(t)
	own, _ := track.ParsePR("https://github.com/acme/api/pull/300")
	own.State = track.PROpen
	own.Health = track.Health{Base: "main", HeadBranch: main.Repos[0].Branch}
	gh.branches[main.Repos[0].Branch] = []track.PR{own}
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	merge(gh, main.Repos[0].Branch, own)
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if got := fromGitHub(t, f, main.ID); len(got) != 1 || got[0] != "event: PR acme/api#300 was merged into main." {
		t.Errorf("the main track's relay: %q; want its own PR's merge", got)
	}
	if now, _ := f.store.Track(ctx, main.ID); !now.Open() {
		t.Error("a main track's merge ended it: only side tracks end on merge")
	}
}

func TestEndOnMergeLeavesASideTrackOpen(t *testing.T) {
	ctx := context.Background()
	named := func(st track.Track) string {
		return "event: @" + st.Side + ", side track relay-store: PR acme/api#231 was merged into main."
	}

	t.Run("off", func(t *testing.T) {
		f, main, st, gh, pr := sidePRFixture(t)
		off := false
		f.svc.Settings = func() (settings.Settings, error) {
			return settings.Settings{GitHub: settings.GitHub{EndOnMerge: &off}}, nil
		}
		merge(gh, st.Repos[0].Branch, pr)
		if err := f.svc.PollPRs(ctx); err != nil {
			t.Fatal(err)
		}
		if got := fromGitHub(t, f, main.ID); len(got) != 1 || got[0] != named(st) {
			t.Errorf("the main track's relay: %q; want the merge alone", got)
		}
		if now, _ := f.store.Track(ctx, st.ID); !now.Open() {
			t.Error("ended with end on merge off")
		}
	})

	t.Run("settings unread", func(t *testing.T) {
		f, _, st, gh, pr := sidePRFixture(t)
		f.svc.Settings = func() (settings.Settings, error) { return settings.Settings{}, errors.New("bad yaml") }
		merge(gh, st.Repos[0].Branch, pr)
		if err := f.svc.PollPRs(ctx); err != nil {
			t.Fatal(err)
		}
		if now, _ := f.store.Track(ctx, st.ID); !now.Open() {
			t.Error("ended with settings.yaml unread: nothing acts on its own then")
		}
	})

	t.Run("another PR open", func(t *testing.T) {
		f, main, st, gh, pr := sidePRFixture(t)
		other, _ := track.ParsePR("https://github.com/acme/api/pull/240")
		other.State = track.PRDraft
		if _, err := f.store.SavePR(ctx, st.ID, other, f.svc.now()); err != nil {
			t.Fatal(err)
		}
		merge(gh, st.Repos[0].Branch, pr)
		if err := f.svc.PollPRs(ctx); err != nil {
			t.Fatal(err)
		}
		want := named(st) + " Tracks left the side track open: its PR #240 is still open."
		if got := fromGitHub(t, f, main.ID); len(got) != 1 || got[0] != want {
			t.Errorf("the main track's relay: %q; want\n%s", got, want)
		}
		if now, _ := f.store.Track(ctx, st.ID); !now.Open() {
			t.Error("ended with another PR open")
		}
	})

	t.Run("busy", func(t *testing.T) {
		f, main, st, gh, pr := sidePRFixture(t)
		_, release, err := f.svc.hold(ctx, st.ID)
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		merge(gh, st.Repos[0].Branch, pr)
		if err := f.svc.PollPRs(ctx); err != nil {
			t.Fatal(err)
		}
		want := named(st) + " Tracks couldn't end the side track: relay-store is busy."
		if got := fromGitHub(t, f, main.ID); len(got) != 1 || got[0] != want {
			t.Errorf("the main track's relay: %q; want\n%s", got, want)
		}
		if now, _ := f.store.Track(ctx, st.ID); !now.Open() {
			t.Error("ended while busy")
		}
	})

	t.Run("its main track ended", func(t *testing.T) {
		f, main, st, gh, pr := sidePRFixture(t)
		if err := f.store.SetState(ctx, main.ID, main.State.Apply(track.Ended, f.svc.now())); err != nil {
			t.Fatal(err)
		}
		merge(gh, st.Repos[0].Branch, pr)
		if err := f.svc.PollPRs(ctx); err != nil {
			t.Fatal(err)
		}
		if got := fromGitHub(t, f, st.ID); len(got) != 1 || got[0] != "event: PR acme/api#231 was merged into main." {
			t.Errorf("the side track's relay: %q; want the merge, for it to decide", got)
		}
		if now, _ := f.store.Track(ctx, st.ID); !now.Open() {
			t.Error("ended with no main track to run it")
		}
	})
}

// A side track stacked on one whose PR merged is restacked once, as
// before, though the main track has the merged PR too and the one below
// ends on merge.
func TestEndOnMergeKeepsTheRestack(t *testing.T) {
	ctx := context.Background()
	f, main, lower, upper := stackedFixture(t)
	gh := &fakeGitHub{}
	f.svc.GitHub = gh
	below, _ := track.ParsePR("https://github.com/acme/api/pull/232")
	below.State = track.PROpen
	below.Health = track.Health{Base: "main", Head: "0123456789", HeadBranch: lower.Repos[0].Branch, Mergeable: track.MergeClean}
	gh.branches = map[string][]track.PR{lower.Repos[0].Branch: {below}}
	gh.health = map[string]track.Health{below.URL: below.Health}
	if err := f.svc.SeePRs(ctx, main.ID, []string{below.URL}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	merge(gh, lower.Repos[0].Branch, below)
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if got := waitingFor(t, f, upper.ID); len(got) != 1 || !strings.HasPrefix(got[0], "restack: ") {
		t.Errorf("waiting for the side track above: %q; want one restack", got)
	}
	want := []string{
		"notice: @" + upper.Side + ", side track relay-cli: the PR below it, PR acme/api#232, was merged into main. Tracks tells it to restack, once its agent is free.",
		"event: @" + lower.Side + ", side track relay-store: PR acme/api#232 was merged into main. Tracks ended the side track.",
	}
	if got := fromGitHub(t, f, main.ID); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the main track's relay:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if now, _ := f.store.Track(ctx, lower.ID); now.Open() {
		t.Error("the side track below is open: want it ended on merge")
	}
	if now, _ := f.store.Track(ctx, upper.ID); !now.Open() || now.Repos[0].Base != "main" {
		t.Errorf("the side track above: open %v, base %q; want open, on main", now.Open(), now.Repos[0].Base)
	}
}

func TestMergeEndNote(t *testing.T) {
	for _, tc := range []struct {
		end  bool
		why  string
		err  error
		want string
	}{
		{true, "", nil, " Tracks ended the side track."},
		{true, "", Problem("relay-store is busy."), " Tracks couldn't end the side track: relay-store is busy."},
		{true, "", errors.New("tmux:\n  no server"), " Tracks couldn't end the side track: tmux: no server."},
		{false, "its PR #240 is still open", nil, " Tracks left the side track open: its PR #240 is still open."},
		{false, "", nil, ""},
	} {
		if got := mergeEndNote(tc.end, tc.why, tc.err); got != tc.want {
			t.Errorf("mergeEndNote(%v, %q, %v) = %q, want %q", tc.end, tc.why, tc.err, got, tc.want)
		}
	}
}

// The user is notified of a side track's PR once, as the side track's,
// though the main track's agent announced it too.
func TestASideTracksPRNotifiesOnce(t *testing.T) {
	ctx := context.Background()
	f, main, st := sideFixture(t)
	var told []string
	f.svc.Notify = func(n Notice) {
		if n.Event == settings.NotifyPROpened || n.Event == settings.NotifyPRSettled {
			told = append(told, n.Title)
		}
	}
	gh := &fakeGitHub{}
	f.svc.GitHub = gh
	pr, _ := track.ParsePR("https://github.com/acme/api/pull/231")
	pr.State = track.PROpen
	pr.Health = track.Health{Base: "main", HeadBranch: st.Repos[0].Branch}
	gh.branches = map[string][]track.PR{st.Repos[0].Branch: {pr}}
	// Its agent's `gh pr create`, then the main track's TRACKS_PR_URL=.
	for _, id := range []string{st.ID, main.ID} {
		if err := f.svc.SeePRs(ctx, id, []string{pr.URL}); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	merge(gh, st.Repos[0].Branch, pr)
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	want := []string{"Tracks: relay-store opened a PR", "Tracks: relay-store's PR was merged"}
	if strings.Join(told, "\n") != strings.Join(want, "\n") {
		t.Errorf("notified:\n%s\nwant\n%s", strings.Join(told, "\n"), strings.Join(want, "\n"))
	}
}
