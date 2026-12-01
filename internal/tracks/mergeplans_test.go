package tracks

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/decision"
	"github.com/bluegardenproject/tracks/internal/mergeplan"
	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/settings"
	"github.com/bluegardenproject/tracks/internal/track"
)

func setupMergePlanFixture(t *testing.T, mergePlansOn bool) (*fixture, *fakeGitHub) {
	t.Helper()
	f := newFixture(t)
	ctx := context.Background()
	if err := f.store.AddTrack(ctx, track.Track{ID: "main", Kind: track.Work, Name: "main", Engine: "claude"}); err != nil {
		t.Fatal(err)
	}
	if err := f.store.AddTrack(ctx, track.Track{ID: "side1", Kind: track.Work, Name: "side", Parent: "main", Side: "side-111111", Engine: "claude"}); err != nil {
		t.Fatal(err)
	}
	gh := &fakeGitHub{
		states:          map[string]track.PRState{},
		health:          map[string]track.Health{},
		allowed:         map[string]mergeplan.AllowedMethods{},
		hasMergeCommits: map[string]bool{},
		mergeErr:        map[string]error{},
	}
	f.svc.GitHub = gh
	f.svc.Settings = func() (settings.Settings, error) {
		return settings.Settings{GitHub: settings.GitHub{MergePlans: mergePlansOn}}, nil
	}
	return f, gh
}

func TestProposeMergePlanRefusedWhenSettingOff(t *testing.T) {
	f, _ := setupMergePlanFixture(t, false)
	_, err := f.svc.ProposeMergePlan(context.Background(), "main", []string{"https://github.com/acme/api/pull/1"})
	var prob Problem
	if !errors.As(err, &prob) || !strings.Contains(err.Error(), "Let Tracks merge approved plans") {
		t.Fatalf("got %v, want Problem mentioning the setting", err)
	}
}

func TestProposeMergePlanRefusedForSideTrack(t *testing.T) {
	f, _ := setupMergePlanFixture(t, true)
	_, err := f.svc.ProposeMergePlan(context.Background(), "side1", []string{"https://github.com/acme/api/pull/1"})
	var prob Problem
	if !errors.As(err, &prob) || !strings.Contains(err.Error(), "side track") {
		t.Fatalf("got %v, want Problem refusing side track", err)
	}
}

func TestMergePlanApproveAndDriveInOrder(t *testing.T) {
	ctx := context.Background()
	f, gh := setupMergePlanFixture(t, true)
	u1 := "https://github.com/acme/api/pull/10"
	u2 := "https://github.com/acme/api/pull/11"
	gh.states[u1], gh.states[u2] = track.PROpen, track.PROpen
	gh.health[u1] = track.Health{Base: "main", Head: "1111111aaaa", Mergeable: track.MergeClean, Checks: track.ChecksPassing}
	gh.health[u2] = track.Health{Base: "main", Head: "2222222bbbb", Mergeable: track.MergeClean, Checks: track.ChecksPassing}
	gh.allowed[u1] = mergeplan.AllowedMethods{Rebase: true}
	gh.allowed[u2] = mergeplan.AllowedMethods{Rebase: true, Squash: true}

	plan, err := f.svc.ProposeMergePlan(ctx, "main", []string{u1, u2})
	if err != nil {
		t.Fatalf("ProposeMergePlan: %v", err)
	}
	if plan.State != mergeplan.Pending || plan.DecisionID == 0 {
		t.Fatalf("plan = %+v", plan)
	}

	// Poll while still pending: must NOT merge.
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if len(gh.merges) != 0 {
		t.Fatalf("merged before approval: %+v", gh.merges)
	}

	// Approve in Relay Station.
	if _, err := f.svc.AnswerDecision(ctx, "main", plan.DecisionID, decision.Answer{Option: mergeplan.ApproveOption}); err != nil {
		t.Fatal(err)
	}

	// Tick 1: merges PR #10 only (waits for poll to see it merged before #11).
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if len(gh.merges) != 1 || gh.merges[0] != (mergeCall{URL: u1, Method: mergeplan.Rebase, SHA: "1111111aaaa"}) {
		t.Fatalf("after tick 1 merges = %+v", gh.merges)
	}

	// Tick 2: PR #10 still open in GitHub -> waits, doesn't merge #11 yet.
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if len(gh.merges) != 1 {
		t.Fatalf("after tick 2 merges = %+v, want still 1", gh.merges)
	}

	// Tick 3: PR #10 is now merged -> marks #10 merged and waits for the
	// next poll (same repo) so GitHub refreshes #11's mergeability/base.
	gh.states[u1] = track.PRMerged
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if len(gh.merges) != 1 {
		t.Fatalf("after tick 3 merges = %+v, want still 1 before fresh post-merge poll", gh.merges)
	}

	// Tick 4: fresh poll after #10 merged -> merges #11!
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if len(gh.merges) != 2 || gh.merges[1] != (mergeCall{URL: u2, Method: mergeplan.Rebase, SHA: "2222222bbbb"}) {
		t.Fatalf("after tick 4 merges = %+v", gh.merges)
	}

	// Tick 5: PR #11 is now merged -> plan is done.
	gh.states[u2] = track.PRMerged
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := f.store.MergePlan(ctx, plan.ID)
	if err != nil || got.State != mergeplan.Done {
		t.Fatalf("final plan = %+v, %v; want done", got, err)
	}
}

func TestMergePlanHeadSHAChangePausesAndReapproves(t *testing.T) {
	ctx := context.Background()
	f, gh := setupMergePlanFixture(t, true)
	u1 := "https://github.com/acme/api/pull/20"
	gh.states[u1] = track.PROpen
	gh.health[u1] = track.Health{Base: "main", Head: "aaaaaaa1111", Mergeable: track.MergeClean, Checks: track.ChecksPassing}
	gh.allowed[u1] = mergeplan.AllowedMethods{Rebase: true}

	plan, err := f.svc.ProposeMergePlan(ctx, "main", []string{u1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.AnswerDecision(ctx, "main", plan.DecisionID, decision.Answer{Option: mergeplan.ApproveOption}); err != nil {
		t.Fatal(err)
	}

	// New commit pushed before poll tick!
	gh.health[u1] = track.Health{Base: "main", Head: "bbbbbbb2222", Mergeable: track.MergeClean, Checks: track.ChecksPassing}
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if len(gh.merges) != 0 {
		t.Fatalf("must not merge changed SHA: %+v", gh.merges)
	}
	got, err := f.store.MergePlan(ctx, plan.ID)
	if err != nil || got.State != mergeplan.Paused || got.DecisionID == 0 || got.Items[0].PendingSHA != "bbbbbbb2222" {
		t.Fatalf("expected paused with re-approval decision: %+v, %v", got, err)
	}

	// Approve new commit.
	if _, err := f.svc.AnswerDecision(ctx, "main", got.DecisionID, decision.Answer{Option: mergeplan.ApproveOption}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if len(gh.merges) != 1 || gh.merges[0].SHA != "bbbbbbb2222" {
		t.Fatalf("expected merge at new SHA, got %+v", gh.merges)
	}
}

func TestMergePlanStopResumeAndCancel(t *testing.T) {
	ctx := context.Background()
	f, gh := setupMergePlanFixture(t, true)
	u1 := "https://github.com/acme/api/pull/30"
	gh.states[u1] = track.PRDraft
	gh.health[u1] = track.Health{Base: "main", Head: "aaaaaaa1111", Mergeable: track.MergeClean, Checks: track.ChecksPassing}
	gh.allowed[u1] = mergeplan.AllowedMethods{Rebase: true}

	plan, err := f.svc.ProposeMergePlan(ctx, "main", []string{u1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.AnswerDecision(ctx, "main", plan.DecisionID, decision.Answer{Option: mergeplan.ApproveOption}); err != nil {
		t.Fatal(err)
	}

	// Draft PR stops the plan and sends an @tracks event.
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	got, _ := f.store.MergePlan(ctx, plan.ID)
	if got.State != mergeplan.Stopped || !strings.Contains(got.Items[0].Reason, "draft") {
		t.Fatalf("expected stopped on draft: %+v", got)
	}
	log, _ := f.store.RelayLog(ctx, "main")
	foundEvent := false
	for _, m := range log {
		if m.From == relay.TracksHandle && m.Kind == relay.Event && strings.Contains(m.Body, "draft") {
			foundEvent = true
		}
	}
	if !foundEvent {
		t.Fatalf("expected @tracks event waking main track, log=%+v", log)
	}

	// Mark ready and resume.
	gh.states[u1] = track.PROpen
	if _, err := f.svc.ResumeMergePlan(ctx, "main", plan.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if len(gh.merges) != 1 {
		t.Fatalf("expected merge after resume, got %+v", gh.merges)
	}

	// Cancel a pending plan by user withdraws its decision and tells main track.
	u2 := "https://github.com/acme/api/pull/31"
	gh.states[u2] = track.PROpen
	gh.health[u2] = track.Health{Base: "main", Head: "ccccccc3333", Mergeable: track.MergeClean, Checks: track.ChecksPassing}
	gh.allowed[u2] = mergeplan.AllowedMethods{Rebase: true}
	plan2, err := f.svc.ProposeMergePlan(ctx, "main", []string{u2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CancelMergePlan(ctx, "main", plan2.ID, true); err != nil {
		t.Fatal(err)
	}
	d, _ := f.store.Decision(ctx, plan2.DecisionID)
	if d.State != decision.Withdrawn {
		t.Errorf("decision state = %s, want withdrawn", d.State)
	}
}

func TestGHMergePRUsesMatchHeadCommit(t *testing.T) {
	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args.txt")
	fakeGH := filepath.Join(dir, "gh")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > " + argsFile + "\n"
	if err := os.WriteFile(fakeGH, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	g := GH{Program: fakeGH}
	if err := g.MergePR(context.Background(), "https://github.com/acme/api/pull/9", mergeplan.Rebase, "abc1234"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	want := "pr\nmerge\nhttps://github.com/acme/api/pull/9\n--rebase\n--match-head-commit\nabc1234\n"
	if string(got) != want {
		t.Fatalf("gh args = %q, want %q", string(got), want)
	}
	if err := g.MergePR(context.Background(), "https://github.com/acme/api/pull/9", mergeplan.Rebase, ""); err == nil {
		t.Fatal("expected error when headSHA is empty")
	}
}

func TestPollAnswerReadsAllowedMethodsAndMergeCommits(t *testing.T) {
	out := []byte(`{
		"data": {
			"viewer": {"login": "alice"},
			"p0": {
				"mergeCommitAllowed": false,
				"squashMergeAllowed": false,
				"rebaseMergeAllowed": true,
				"pullRequest": {
					"url": "https://github.com/acme/api/pull/5",
					"state": "OPEN",
					"isDraft": false,
					"mergeable": "MERGEABLE",
					"baseRefName": "main",
					"headRefOid": "deadbeef1234",
					"headRefName": "feat",
					"commits": {"nodes": [{"commit": {"statusCheckRollup": {"contexts": {"nodes": [{"__typename": "CheckRun", "name": "test", "status": "COMPLETED", "conclusion": "SUCCESS"}]}}}}]},
					"history": {"nodes": [{"commit": {"parents": {"totalCount": 1}}}, {"commit": {"parents": {"totalCount": 2}}}]},
					"reviewThreads": {"nodes": []}
				}
			}
		}
	}`)
	pr, _ := track.ParsePR("https://github.com/acme/api/pull/5")
	a := Answer{Branches: map[BranchQuery][]PRFacts{}, PRs: map[string]PRFacts{}}
	if err := pollAnswer(out, nil, []track.PR{pr}, a); err != nil {
		t.Fatal(err)
	}
	f := a.PRs[pr.URL]
	if !f.Allowed.Rebase || f.Allowed.Merge || f.Allowed.Squash {
		t.Errorf("Allowed = %+v, want rebase only", f.Allowed)
	}
	if !f.HasMergeCommits {
		t.Errorf("HasMergeCommits = false, want true")
	}
	if f.Health.Head != "deadbeef1234" || f.Health.Checks != track.ChecksPassing || f.Health.Mergeable != track.MergeClean {
		t.Errorf("Health = %+v", f.Health)
	}
}
