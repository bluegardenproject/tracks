package tracks

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/review"
	"github.com/bluegardenproject/tracks/internal/settings"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/trackwin"
	"github.com/bluegardenproject/tracks/internal/train"
)

// trainsFixture is a fixture with track r, its window and a reviewer
// on engine, not yet started.
func trainsFixture(t *testing.T, engine string) (*fixture, *fakeReviewers, string) {
	t.Helper()
	f := newFixture(t)
	worktree := t.TempDir()
	if err := f.store.AddTrack(context.Background(), track.Track{ID: "r", Kind: track.Work, Name: "r", Engine: "claude",
		Repos: []track.Repo{{Name: "api", Worktree: worktree}}}); err != nil {
		t.Fatal(err)
	}
	f.windows.windows = append(f.windows.windows, trackwin.Info{Window: "@r", Track: "r", Name: "r"})
	panes := &fakeReviewers{}
	f.svc.Reviewers = panes
	f.svc.Settings = func() (settings.Settings, error) {
		return settings.Settings{Engines: f.engines, Agents: settings.Agents{Reviewer: &settings.Agent{Engine: engine, Model: "m1"}}}, nil
	}
	return f, panes, worktree
}

func startReview(t *testing.T, f *fixture, worktree string) string {
	t.Helper()
	if _, err := f.svc.StartReview(context.Background(), ReviewRequest{ID: "r", Dir: worktree,
		Packet: review.Packet{Diffs: []review.FileDiff{{Path: "a", Text: "+changed\n"}}}}); err != nil {
		t.Fatal(err)
	}
	run, err := os.ReadFile(filepath.Join(f.svc.reviewDir("r"), "run"))
	if err != nil {
		t.Fatal(err)
	}
	return string(run)
}

func oneTrain(t *testing.T, f *fixture) train.Train {
	t.Helper()
	trains, err := f.svc.Trains(context.Background(), "r")
	if err != nil || len(trains) != 1 {
		t.Fatalf("trains %+v, %v; want the reviewer", trains, err)
	}
	return trains[0]
}

func TestTrainsListTheReviewer(t *testing.T) {
	ctx := context.Background()
	f, panes, worktree := trainsFixture(t, "cursor")
	if trains, err := f.svc.Trains(ctx, "r"); err != nil || len(trains) != 0 {
		t.Fatalf("trains %+v, %v before a review; want none", trains, err)
	}
	run := startReview(t, f, worktree)
	tr := oneTrain(t, f)
	if !strings.HasPrefix(tr.Handle, "reviewer-") || train.CheckHandle(tr.Handle) != nil || tr.Agent != train.Reviewer || tr.Engine != "Cursor (m1)" || tr.Status != track.Active || tr.Outcome.ID != "" {
		t.Errorf("reviewing: %+v", tr)
	}
	if err := f.svc.ReviewReply(ctx, "r", run, "Fine.\nREVIEW OUTCOME: pass"); err != nil {
		t.Fatal(err)
	}
	if tr := oneTrain(t, f); tr.Status != track.Done || tr.Outcome != train.Pass || tr.Asking {
		t.Errorf("report in: %s %s, asking %v; want done pass, not asked", tr.Status.ID, tr.Outcome.ID, tr.Asking)
	}
	question := filepath.Join(f.svc.reviewDir("r"), "question.md")
	if err := os.WriteFile(question, []byte("Why?"), 0o600); err != nil {
		t.Fatal(err)
	}
	if tr := oneTrain(t, f); tr.Status != track.Active || tr.Outcome != train.Pass || !tr.Asking {
		t.Errorf("asked a question: %s %s, asking %v; want active pass, asked", tr.Status.ID, tr.Outcome.ID, tr.Asking)
	}
	if err := os.Remove(question); err != nil {
		t.Fatal(err)
	}
	panes.state = ReviewerState{}
	if trains, err := f.svc.Trains(ctx, "r"); err != nil || len(trains) != 0 {
		t.Errorf("pane gone: trains %+v, %v; want none", trains, err)
	}
	if _, err := f.svc.Trains(ctx, "gone"); err == nil {
		t.Error("a track that's gone listed trains")
	}
}

func TestTrainsSeeClaudeAskTrust(t *testing.T) {
	f, panes, worktree := trainsFixture(t, "claude")
	startReview(t, f, worktree)
	panes.screen = " Quick safety check: Is this a project you created or one you trust?\n ❯ No, exit\n   Yes, I trust this folder"
	if tr := oneTrain(t, f); tr.Status != track.ActionRequired || tr.Engine != "Claude Code (m1)" {
		t.Errorf("asking trust: %s on %q, want action required on Claude Code (m1)", tr.Status.ID, tr.Engine)
	}
}

func TestEndTrain(t *testing.T) {
	ctx := context.Background()
	f, panes, worktree := trainsFixture(t, "cursor")
	var problem Problem
	if _, err := f.svc.EndTrain(ctx, "r", "reviewer"); !errors.As(err, &problem) {
		t.Errorf("ending a reviewer that isn't there: %v, want a Problem", err)
	}
	startReview(t, f, worktree)
	for _, handle := range []string{"detective", "Reviewer"} {
		if _, err := f.svc.EndTrain(ctx, "r", handle); !errors.As(err, &problem) {
			t.Errorf("ending %q: %v, want a Problem", handle, err)
		}
	}
	name, err := f.svc.EndTrain(ctx, "r", "reviewer")
	if err != nil || name != "r" || len(panes.closed) != 1 {
		t.Fatalf("ending the reviewer: %q, %v, closed %v", name, err, panes.closed)
	}
	if trains, err := f.svc.Trains(ctx, "r"); err != nil || len(trains) != 0 {
		t.Errorf("trains %+v, %v after the reviewer ended; want none", trains, err)
	}
}

// A review's run and hidden session go with its track, so tracks
// review --wait doesn't wait on a reviewer that's gone and no pane
// outlives the track.
func TestReviewGoesWithTheTrack(t *testing.T) {
	ctx := context.Background()
	for _, end := range []struct {
		name       string
		wantHidden bool
		do         func(f *fixture) error
	}{
		{"End", false, func(f *fixture) error { return f.svc.End(ctx, "r") }},
		{"End without window", true, func(f *fixture) error { f.windows.windows = nil; return f.svc.End(ctx, "r") }},
		{"Sweep", true, func(f *fixture) error { f.windows.windows = nil; return f.svc.Sweep(ctx) }},
		{"Interrupt", false, func(f *fixture) error { f.windows.windows = nil; _, err := f.svc.Interrupt(ctx); return err }},
	} {
		f, _, worktree := trainsFixture(t, "cursor")
		startReview(t, f, worktree)
		if err := end.do(f); err != nil {
			t.Fatalf("%s: %v", end.name, err)
		}
		if exists(filepath.Join(f.svc.reviewDir("r"), "run")) {
			t.Errorf("after %s the review's run is still there", end.name)
		}
		if end.wantHidden && (len(f.windows.endedHidden) != 1 || f.windows.endedHidden[0] != "r") {
			t.Errorf("after %s EndHidden = %v; want [r]", end.name, f.windows.endedHidden)
		}
		msgs := relayOf(t, f)
		if last := msgs[len(msgs)-1]; last.Kind != relay.Notice || !strings.Contains(last.Body, " left: ") {
			t.Errorf("after %s the relay ends with %+v, want the reviewer's left notice", end.name, last)
		}
	}
}

func TestPollEndsTrainsWhenPRsSettle(t *testing.T) {
	ctx := context.Background()
	f, panes, worktree := trainsFixture(t, "cursor")
	if err := f.store.AddTrack(ctx, track.Track{ID: "p", Kind: track.Work, Name: "p", Engine: "claude",
		Repos: []track.Repo{{Name: "api", Path: "/repo/api", Worktree: worktree, Branch: "tracks/p"}}}); err != nil {
		t.Fatal(err)
	}
	f.windows.windows = append(f.windows.windows, trackwin.Info{Window: "@p", Track: "p", Name: "p"})
	gh := &fakeGitHub{}
	f.svc.GitHub = gh

	startOn := func(id string) string {
		t.Helper()
		s, err := f.svc.StartReview(ctx, ReviewRequest{ID: id, Dir: worktree,
			Packet: review.Packet{Diffs: []review.FileDiff{{Path: "a", Text: "+changed\n"}}}})
		if err != nil {
			t.Fatal(err)
		}
		return s.Handle
	}

	// Open PR: reviewer stays.
	pr1, _ := track.ParsePR("https://github.com/acme/api/pull/10")
	pr1.State = track.PROpen
	pr2, _ := track.ParsePR("https://github.com/acme/api/pull/11")
	pr2.State = track.PRDraft
	gh.branches = map[string][]track.PR{"tracks/p": {pr1, pr2}}
	h := startOn("p")
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if trs, err := f.svc.Trains(ctx, "p"); err != nil || len(trs) != 1 {
		t.Fatalf("with open+draft PRs: trains %+v, %v; want reviewer kept", trs, err)
	}

	// One merged, one still draft: reviewer stays.
	pr1.State = track.PRMerged
	gh.branches["tracks/p"] = []track.PR{pr1, pr2}
	gh.states = map[string]track.PRState{pr1.URL: track.PRMerged, pr2.URL: track.PRDraft}
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if trs, err := f.svc.Trains(ctx, "p"); err != nil || len(trs) != 1 {
		t.Fatalf("with merged+draft PRs: trains %+v, %v; want reviewer kept", trs, err)
	}

	// Both settled, but reviewer is being asked a question: stays.
	pr2.State = track.PRClosed
	gh.branches["tracks/p"] = []track.PR{pr1, pr2}
	gh.states[pr2.URL] = track.PRClosed
	dir := f.svc.reviewDir("p")
	question := filepath.Join(dir, "question.md")
	if err := os.WriteFile(question, []byte("Why?"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if trs, err := f.svc.Trains(ctx, "p"); err != nil || len(trs) != 1 {
		t.Fatalf("while asking: trains %+v, %v; want reviewer kept", trs, err)
	}

	// Question answered, but messages are held for Collect: stays.
	if err := os.Remove(question); err != nil {
		t.Fatal(err)
	}
	f.svc.setHeld("p", []relay.Message{{From: h}})
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if trs, err := f.svc.Trains(ctx, "p"); err != nil || len(trs) != 1 {
		t.Fatalf("while held: trains %+v, %v; want reviewer kept", trs, err)
	}

	// Held cleared: next poll ends the reviewer as tracks train end does.
	f.svc.setHeld("p", nil)
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if trs, err := f.svc.Trains(ctx, "p"); err != nil || len(trs) != 0 {
		t.Fatalf("after PRs settled: trains %+v, %v; want none", trs, err)
	}
	if len(panes.closed) != 1 || panes.closed[0] != "p "+h {
		t.Errorf("closed %v; want [p %s]", panes.closed, h)
	}
	if exists(dir) {
		t.Errorf("reviewer dir %s still exists after poll ended it", dir)
	}
	msgs, err := f.store.RelayUnread(ctx, "p", relay.TrackHandle)
	if err != nil || len(msgs) == 0 || !strings.Contains(msgs[len(msgs)-1].Body, " left: it was ended.") {
		t.Errorf("relay after poll ended reviewer: %+v, %v; want left notice", msgs, err)
	}

	// A new reviewer started after the PRs already settled is not ended by
	// later polls (e.g. rework or another repo's changes before opening a new PR).
	startOn("p")
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	if trs, err := f.svc.Trains(ctx, "p"); err != nil || len(trs) != 1 {
		t.Errorf("new reviewer after PRs settled: trains %+v, %v; want it kept", trs, err)
	}
}

func TestSideTrackMergeEndsItsTrainsAndKeepsMainTracks(t *testing.T) {
	ctx := context.Background()
	f, main, st, gh, pr := sidePRFixture(t)
	panes := &fakeReviewers{}
	f.svc.Reviewers = panes
	f.svc.Settings = func() (settings.Settings, error) {
		return settings.Settings{Engines: f.engines, Agents: settings.Agents{Reviewer: &settings.Agent{Engine: "cursor", Model: "m1"}}}, nil
	}
	for _, tc := range []struct{ id, wt string }{{main.ID, main.Repos[0].Worktree}, {st.ID, st.Repos[0].Worktree}} {
		if _, err := f.svc.StartReview(ctx, ReviewRequest{ID: tc.id, Dir: tc.wt,
			Packet: review.Packet{Diffs: []review.FileDiff{{Path: "a", Text: "+changed\n"}}}}); err != nil {
			t.Fatal(err)
		}
	}
	sideDir := f.svc.reviewDir(st.ID)

	merge(gh, st.Repos[0].Branch, pr)
	if err := f.svc.PollPRs(ctx); err != nil {
		t.Fatal(err)
	}
	// Side track ended on merge and took its reviewer with it.
	if now, err := f.store.Track(ctx, st.ID); err != nil || now.Open() {
		t.Fatalf("side track open (%v); want ended on merge", err)
	}
	if exists(sideDir) {
		t.Errorf("side track reviewer dir %s still exists after merge", sideDir)
	}
	if len(f.windows.closed) == 0 || f.windows.closed[len(f.windows.closed)-1] != "@relay-store" {
		t.Errorf("closed = %v; want @relay-store", f.windows.closed)
	}
	// Main track's only PR was the side track's echo: its reviewer stays.
	if trs, err := f.svc.Trains(ctx, main.ID); err != nil || len(trs) != 1 {
		t.Errorf("main track trains = %+v, %v; want its reviewer kept (side PR is an echo)", trs, err)
	}
}
