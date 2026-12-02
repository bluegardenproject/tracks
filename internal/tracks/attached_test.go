package tracks

import (
	"context"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/settings"
	"github.com/bluegardenproject/tracks/internal/track"
)

func noop(string) {}

func TestAttachAndDetachPR(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	url := "https://github.com/other/repo/pull/42"
	ownURL := "https://github.com/acme/api/pull/7"
	missingURL := "https://github.com/other/repo/pull/404"
	gh := &fakeGitHub{
		states:  map[string]track.PRState{url: track.PROpen, ownURL: track.PROpen},
		missing: map[string]bool{missingURL: true},
	}
	f.svc.GitHub = gh

	work, err := f.svc.Create(ctx, Request{Kind: track.Work, Name: "main", Repos: []string{"api"}, Prompt: "work"}, noop)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := f.svc.Create(ctx, Request{Kind: track.Plan, Name: "planner", Prompt: "plan"}, noop)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.SeePRs(ctx, work.Track.ID, []string{ownURL}); err != nil {
		t.Fatal(err)
	}

	// Refuse invalid URL and unreadable PR.
	if _, err := f.svc.AttachPR(ctx, work.Track.ID, "not-a-url"); err == nil {
		t.Error("invalid URL was accepted")
	}
	if _, err := f.svc.AttachPR(ctx, work.Track.ID, missingURL); err == nil {
		t.Error("unreadable PR was accepted")
	}

	// Attaching own PR says so and changes nothing.
	res, err := f.svc.AttachPR(ctx, work.Track.ID, ownURL)
	if err != nil || !res.AlreadyOwn || !strings.Contains(res.Message(), "already this track's own PR") {
		t.Fatalf("attach own PR = %+v, %v", res, err)
	}
	got, _ := f.store.Track(ctx, work.Track.ID)
	if len(got.PRs) != 1 || got.PRs[0].Attached() {
		t.Fatalf("own PR role changed: %+v", got.PRs)
	}

	// Attach external PR on Plan track (not a Work track, repo not in track).
	res, err = f.svc.AttachPR(ctx, plan.Track.ID, url)
	if err != nil || res.AlreadyOwn || res.AlreadyAttached || !res.PR.Attached() {
		t.Fatalf("attach on plan track = %+v, %v", res, err)
	}
	if !strings.Contains(res.Message(), "Attached PR other/repo#42.") {
		t.Errorf("message = %q", res.Message())
	}

	// Signals shows watched PR; RelayStation reports attached URLs.
	sig, err := f.svc.Signals(ctx, plan.Track.ID)
	if err != nil || len(sig.Watching) != 1 || sig.Watching[0].PR != "other/repo#42" {
		t.Errorf("Signals.Watching = %+v, %v", sig.Watching, err)
	}
	log, err := f.svc.RelayStation(ctx, plan.Track.ID)
	if err != nil || len(log.Attached) != 1 || log.Attached[0] != url {
		t.Errorf("RelayStation.Attached = %+v, %v", log.Attached, err)
	}

	// Attaching a PR another track owns or watches is allowed and names who has it.
	res, err = f.svc.AttachPR(ctx, plan.Track.ID, ownURL)
	if err != nil || len(res.Others) != 1 || res.Others[0].Name != "main" || res.Others[0].Role != track.PROwn {
		t.Fatalf("attach PR owned by main = %+v, %v", res, err)
	}
	if !strings.Contains(res.Message(), "owned by main") {
		t.Errorf("message = %q; want owned by main", res.Message())
	}
	res, err = f.svc.AttachPR(ctx, work.Track.ID, url)
	if err != nil || len(res.Others) != 1 || res.Others[0].Name != "planner" || res.Others[0].Role != track.PRAttached {
		t.Fatalf("attach PR watched by planner = %+v, %v", res, err)
	}
	if !strings.Contains(res.Message(), "also watched by planner") {
		t.Errorf("message = %q; want also watched by planner", res.Message())
	}

	// Detach refuses own PR and unattached PR; succeeds for attached PR.
	if _, err := f.svc.DetachPR(ctx, work.Track.ID, ownURL); err == nil {
		t.Error("detaching own PR succeeded")
	}
	if _, err := f.svc.DetachPR(ctx, plan.Track.ID, url); err != nil {
		t.Fatalf("detach attached PR: %v", err)
	}
	if _, err := f.svc.DetachPR(ctx, plan.Track.ID, url); err == nil {
		t.Error("detaching already-detached PR succeeded")
	}
}

func TestAttachedPREventsAndNoAutoActions(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	// Enable every automatic GitHub policy and end-on-merge.
	auto := true
	f.svc.Settings = func() (settings.Settings, error) {
		return settings.Settings{
			Engines: settings.Engines{Claude: &settings.Engine{}},
			GitHub: settings.GitHub{
				Conflicts:     settings.PolicyAuto,
				CIFailed:      settings.PolicyAuto,
				ReviewThreads: settings.PolicyAuto,
				EndOnMerge:    &auto,
			},
		}, nil
	}
	url := "https://github.com/other/repo/pull/55"
	gh := &fakeGitHub{
		states:  map[string]track.PRState{url: track.PROpen},
		health:  map[string]track.Health{url: {Base: "main", Head: "aaa1111", Mergeable: track.MergeClean, Checks: track.ChecksPassing}},
		threads: map[string]int{url: 0},
	}
	f.svc.GitHub = gh

	main, err := f.svc.Create(ctx, Request{Kind: track.Work, Name: "main", Repos: []string{"api"}, Prompt: "main"}, noop)
	if err != nil {
		t.Fatal(err)
	}
	st, err := f.svc.Create(ctx, Request{Kind: track.Work, Name: "side", Repos: []string{"api"}, Prompt: "side", Parent: main.Track.ID, Side: true}, noop)
	if err != nil {
		t.Fatal(err)
	}
	ask, err := f.svc.Create(ctx, Request{Kind: track.Ask, Name: "asker", Prompt: "ask"}, noop)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.AttachPR(ctx, st.Track.ID, url); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.AttachPR(ctx, ask.Track.ID, url); err != nil {
		t.Fatal(err)
	}

	// CI fails, conflicts appear, and a review thread arrives.
	gh.health[url] = track.Health{Base: "main", Head: "bbb2222", Mergeable: track.MergeConflicts, Checks: track.ChecksFailing, Failing: []string{"test"}}
	gh.threads[url] = 2
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.CountComments(ctx); err != nil {
		t.Fatal(err)
	}

	// No automatic instructions were queued for the side track.
	if ins, err := f.store.WaitingInstructions(ctx); err != nil || len(ins) != 0 {
		t.Fatalf("automatic instructions queued for attached PR: %+v, %v", ins, err)
	}

	// Both the side track and the Ask track got @github events on their own relays.
	for _, id := range []string{st.Track.ID, ask.Track.ID} {
		msgs, err := f.store.RelayLog(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		var bodies []string
		for _, m := range msgs {
			if m.From == relay.GitHubHandle {
				bodies = append(bodies, m.Body)
			}
		}
		joined := strings.Join(bodies, "\n")
		for _, want := range []string{"conflicts", "CI failed", "2 review threads"} {
			if !strings.Contains(joined, want) {
				t.Errorf("track %s missing %q event:\n%s", id, want, joined)
			}
		}
	}

	// Now the attached PR merges: event fires, side track does NOT end, PR stays in history.
	gh.states[url] = track.PRMerged
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	nowSide, err := f.store.Track(ctx, st.Track.ID)
	if err != nil || !nowSide.Open() {
		t.Fatalf("side track ended when attached PR merged: open=%v, err=%v", nowSide.Open(), err)
	}
	if len(nowSide.PRs) != 1 || nowSide.PRs[0].State != track.PRMerged || !nowSide.PRs[0].Attached() {
		t.Errorf("side track PR history = %+v; want merged & attached", nowSide.PRs)
	}
	// Signals.Watching no longer lists the merged attached PR.
	sig, err := f.svc.Signals(ctx, st.Track.ID)
	if err != nil || len(sig.Watching) != 0 {
		t.Errorf("Signals.Watching after merge = %+v, %v; want empty", sig.Watching, err)
	}
}

func TestSideNewTakeOverPR(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	prURL := "https://github.com/acme/api/pull/88"
	forkURL := "https://github.com/acme/api/pull/89"
	otherRepoURL := "https://github.com/other/web/pull/90"
	mergedURL := "https://github.com/acme/api/pull/91"
	gh := &fakeGitHub{
		states: map[string]track.PRState{
			prURL:        track.PROpen,
			forkURL:      track.PROpen,
			otherRepoURL: track.PROpen,
			mergedURL:    track.PRMerged,
		},
		health: map[string]track.Health{
			prURL:        {Base: "main", Head: "abc1234", HeadBranch: "feat/takeover"},
			forkURL:      {Base: "main", Head: "def5678", HeadBranch: "feat/fork"},
			otherRepoURL: {Base: "main", Head: "1112222", HeadBranch: "feat/other"},
			mergedURL:    {Base: "main", Head: "3334444", HeadBranch: "feat/done"},
		},
		forks: map[string]bool{forkURL: true},
	}
	f.svc.GitHub = gh

	main, err := f.svc.Create(ctx, Request{Kind: track.Work, Name: "main", Repos: []string{"api"}, Prompt: "main"}, noop)
	if err != nil {
		t.Fatal(err)
	}
	// Main track attaches the PR first.
	if _, err := f.svc.AttachPR(ctx, main.Track.ID, prURL); err != nil {
		t.Fatal(err)
	}

	// Refuse fork PR, settled PR, PR in another repo, and --pr with --on.
	for _, tc := range []struct {
		name string
		req  Request
		want string
	}{
		{"fork", Request{Kind: track.Work, Prompt: "fix", Parent: main.Track.ID, Side: true, PR: forkURL}, "fork"},
		{"merged", Request{Kind: track.Work, Prompt: "fix", Parent: main.Track.ID, Side: true, PR: mergedURL}, "already merged"},
		{"other repo", Request{Kind: track.Work, Prompt: "fix", Parent: main.Track.ID, Side: true, PR: otherRepoURL}, "isn't among this track's repos"},
		{"with --on", Request{Kind: track.Work, Prompt: "fix", Parent: main.Track.ID, Side: true, PR: prURL, On: "track"}, "together"},
	} {
		if _, err := f.svc.Create(ctx, tc.req, noop); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v; want %q", tc.name, err, tc.want)
		}
	}

	// Take over the PR in a side track.
	created, err := f.svc.Create(ctx, Request{Kind: track.Work, Name: "takeover", Prompt: "finish it", Parent: main.Track.ID, Side: true, PR: prURL}, noop)
	if err != nil {
		t.Fatalf("Create side --pr: %v", err)
	}
	if created.PR != prURL {
		t.Errorf("created.PR = %q, want %q", created.PR, prURL)
	}
	// Side track started on PR's head branch.
	if len(created.Track.Repos) != 1 || created.Track.Repos[0].Branch != "feat/takeover" {
		t.Errorf("side track repos = %+v; want branch feat/takeover", created.Track.Repos)
	}
	// Agent prompt spec got Side.PR.
	if f.engine.spec.Side == nil || f.engine.spec.Side.PR == nil ||
		f.engine.spec.Side.PR.URL != prURL || f.engine.spec.Side.PR.Branch != "feat/takeover" || f.engine.spec.Side.PR.Repo != "api" {
		t.Errorf("agent Side.PR = %+v", f.engine.spec.Side)
	}
	// PR is side track's own PR.
	savedSide, err := f.store.Track(ctx, created.Track.ID)
	if err != nil || len(savedSide.PRs) != 1 || savedSide.PRs[0].URL != prURL || savedSide.PRs[0].Attached() {
		t.Errorf("side track PRs = %+v, %v; want own PR %s", savedSide.PRs, err, prURL)
	}
	// Main track's attachment was detached (one owner).
	savedMain, err := f.store.Track(ctx, main.Track.ID)
	if err != nil || len(savedMain.PRs) != 0 {
		t.Errorf("main track PRs = %+v, %v; want detached", savedMain.PRs, err)
	}
}
