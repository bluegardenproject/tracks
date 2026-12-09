package tracks

import (
	"context"
	"testing"

	"github.com/bluegardenproject/tracks/internal/actions"
	"github.com/bluegardenproject/tracks/internal/mergeplan"
	"github.com/bluegardenproject/tracks/internal/settings"
	"github.com/bluegardenproject/tracks/internal/track"
)

// A branch is updated as its repo's merge methods say, as the last poll
// read them; a repo no poll has read has the agent check.
func TestBranchUpdateFollowsThePolledMethods(t *testing.T) {
	f, _, _ := sideFixture(t)
	if got := f.svc.branchUpdate("acme/api"); got != mergeplan.UpdateCheck {
		t.Errorf("before any poll: %q, want check", got)
	}
	pr := func(repo string, allowed mergeplan.AllowedMethods) PRFacts {
		p, _ := track.ParsePR("https://github.com/" + repo + "/pull/1")
		return PRFacts{PR: p, Allowed: allowed}
	}
	answer := func(facts ...PRFacts) Answer {
		a := Answer{PRs: map[string]PRFacts{}}
		for _, f := range facts {
			a.PRs[f.URL] = f
		}
		return a
	}
	f.svc.keepThreads(answer(
		pr("Acme/API", mergeplan.AllowedMethods{Squash: true, Rebase: true}),
		pr("acme/web", mergeplan.AllowedMethods{Rebase: true}),
	))
	for repo, want := range map[string]mergeplan.Update{
		"acme/api":   mergeplan.UpdateMerge,
		"ACME/web":   mergeplan.UpdateRebase,
		"acme/other": mergeplan.UpdateCheck,
	} {
		if got := f.svc.branchUpdate(repo); got != want {
			t.Errorf("%s: %q, want %q", repo, got, want)
		}
	}
	f.svc.keepThreads(answer(pr("acme/api", mergeplan.AllowedMethods{Rebase: true})))
	if got := f.svc.branchUpdate("acme/api"); got != mergeplan.UpdateRebase {
		t.Errorf("after the repo's settings changed: %q, want rebase", got)
	}
}

// A restack and a conflicts prompt carry the repo's mode.
func TestRestackFollowsTheRepoMode(t *testing.T) {
	for _, tc := range []struct {
		name    string
		allowed mergeplan.AllowedMethods
		want    mergeplan.Update
	}{
		{"squash", mergeplan.AllowedMethods{Squash: true, Rebase: true}, mergeplan.UpdateMerge},
		{"rebase only", mergeplan.AllowedMethods{Rebase: true}, mergeplan.UpdateRebase},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			f, _, lower, upper := stackedFixture(t)
			f.svc.GitHub = &fakeGitHub{}
			f.svc.mu.Lock()
			f.svc.keepMethods("acme/api", tc.allowed)
			f.svc.mu.Unlock()
			if err := f.svc.restack(ctx, lower.ID, mergedBelow(lower)); err != nil {
				t.Fatal(err)
			}
			want := "restack: " + actions.SideRestack("acme/api#232", "relay-store", "main", "0123456", tc.want)
			if got := waitingFor(t, f, upper.ID); len(got) != 1 || got[0] != want {
				t.Errorf("waiting for the stacked side track: %q, want %q", got, want)
			}
		})
	}
}

func TestSideInstructionCarriesTheMode(t *testing.T) {
	st := track.Track{Engine: "claude"}
	pr, _ := track.ParsePR("https://github.com/acme/api/pull/231")
	pr.Health.Base = "main"
	e := ghEvent{Kind: settings.EventConflicts, PR: pr}
	for _, update := range []mergeplan.Update{mergeplan.UpdateMerge, mergeplan.UpdateRebase, mergeplan.UpdateCheck} {
		got, ok := sideInstruction(st, e, true, true, update)
		if want := actions.SideConflicts("acme/api#231", "main", update); !ok || got != want {
			t.Errorf("%s: %q, want %q", update, got, want)
		}
	}
	e = ghEvent{Kind: settings.EventReviewThreads, PR: pr, Threads: 2}
	got, _ := sideInstruction(st, e, true, true, mergeplan.UpdateRebase)
	if want, _ := actions.SideThreads("claude", "acme/api#231", pr.URL, 2, true, true, mergeplan.UpdateRebase); got != want {
		t.Errorf("threads: %q, want %q", got, want)
	}
}
