package tracks

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/review"
	"github.com/bluegardenproject/tracks/internal/settings"
	"github.com/bluegardenproject/tracks/internal/train"
)

// relayOf is every message on track r's relay, oldest first, as the
// track would read it if it had read none.
func relayOf(t *testing.T, f *fixture) []relay.Message {
	t.Helper()
	var out []relay.Message
	for id := int64(1); ; id++ {
		m, err := f.store.RelayMessage(context.Background(), "r", id)
		if err != nil {
			return out
		}
		out = append(out, m)
	}
}

func TestTheReviewerOnTheRelay(t *testing.T) {
	ctx := context.Background()
	f, panes, worktree := trainsFixture(t, "cursor")
	run := startReview(t, f, worktree)
	handle := oneTrain(t, f).Handle
	if !strings.HasPrefix(handle, "reviewer-") || train.CheckHandle(handle) != nil {
		t.Fatalf("the reviewer's handle %q", handle)
	}
	msgs := relayOf(t, f)
	if len(msgs) != 1 || msgs[0].Kind != relay.Notice || msgs[0].From != relay.TracksHandle || msgs[0].To != "" ||
		msgs[0].Body != "@"+handle+" joined: Reviewer on Cursor (m1), reviewing the change." {
		t.Fatalf("after the start: %+v, want the join notice", msgs)
	}

	if err := f.svc.ReviewReply(ctx, "r", run, "Fine.\nREVIEW OUTCOME: pass"); err != nil {
		t.Fatal(err)
	}
	msgs = relayOf(t, f)
	if len(msgs) != 2 || msgs[1].From != handle || msgs[1].To != relay.TrackHandle || msgs[1].Kind != relay.Report || msgs[1].Body != "Fine.\nREVIEW OUTCOME: pass" ||
		msgs[1].Outcome != relay.Pass {
		t.Fatalf("after the report: %+v", msgs)
	}
	if report, err := f.svc.WaitReview(ctx, "r", ""); err != nil || !strings.Contains(report, "Fine.") {
		t.Fatalf("WaitReview = %q, %v", report, err)
	}
	if unread, err := f.svc.RelayRead(ctx, "r", relay.TrackHandle); err != nil || len(unread) != 0 {
		t.Errorf("tracks review printed the report, yet the relay has %+v unread, %v", unread, err)
	}

	asked, err := f.svc.RelaySend(ctx, "r", "reviewer", relay.Question, "Why the cache?", relay.Fields{})
	if err != nil {
		t.Fatal(err)
	}
	if asked.From != relay.TrackHandle || asked.To != handle || asked.Kind != relay.Question || asked.Body != "Why the cache?" {
		t.Errorf("the question as posted: %+v", asked)
	}
	question, _ := os.ReadFile(filepath.Join(f.svc.reviewDir("r"), "question.md"))
	if len(panes.respawned) != 1 || !strings.Contains(panes.respawned[0], "question.md") || !strings.Contains(string(question), questionLead+"Why the cache?") {
		t.Errorf("the question didn't reach the Cursor reviewer: %v, %q", panes.respawned, question)
	}
	if err := f.svc.ReviewReply(ctx, "r", run, "Because it's hot."); err != nil {
		t.Fatal(err)
	}
	if answer, err := f.svc.WaitReview(ctx, "r", ""); err != nil || answer != "Because it's hot." {
		t.Fatalf("the answer: %q, %v", answer, err)
	}
	msgs = relayOf(t, f)
	if last := msgs[len(msgs)-1]; last.From != handle || last.Kind != relay.Answer || last.Body != "Because it's hot." {
		t.Errorf("the answer as posted: %+v", last)
	}
	if unread, err := f.svc.RelayRead(ctx, "r", relay.TrackHandle); err != nil || len(unread) != 0 {
		t.Errorf("the printed answer is still unread: %+v, %v", unread, err)
	}

	if _, err := f.svc.AskReview(ctx, "r", "", "And the lock?"); err != nil {
		t.Fatal(err)
	}
	if last := relayOf(t, f)[len(relayOf(t, f))-1]; last.Kind != relay.Question || last.Body != "And the lock?" || last.To != handle {
		t.Errorf("tracks review --ask didn't post its question: %+v", last)
	}
	// @github's event comes in while tracks review waits.
	if err := f.svc.postGitHub(ctx, "r", "PR acme/api#1 has conflicts with main.", relay.Event, "https://github.com/acme/api/pull/1"); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.ReviewReply(ctx, "r", run, "It's held briefly."); err != nil {
		t.Fatal(err)
	}
	if answer, err := f.svc.WaitReview(ctx, "r", ""); err != nil || answer != "It's held briefly." {
		t.Fatalf("the second answer: %q, %v", answer, err)
	}
	unread, err := f.svc.RelayRead(ctx, "r", relay.TrackHandle)
	if err != nil || len(unread) != 2 || unread[0].From != relay.GitHubHandle || unread[1].Body != "It's held briefly." ||
		!slices.Equal(unread[0].Refs.PRs, []string{"https://github.com/acme/api/pull/1"}) {
		t.Errorf("after the second answer, unread %+v, %v; want @github's event, then the answer again", unread, err)
	}

	run2 := startReview(t, f, worktree)
	second := oneTrain(t, f).Handle
	if second == handle || run2 == run {
		t.Errorf("a new review kept the handle %s", second)
	}
	msgs = relayOf(t, f)
	left, joined := msgs[len(msgs)-2], msgs[len(msgs)-1]
	if left.Body != "@"+handle+" left: a new review replaces it." || !strings.HasPrefix(joined.Body, "@"+second+" joined") {
		t.Errorf("a new review's notices: %q, %q", left.Body, joined.Body)
	}

	if _, err := f.svc.EndTrain(ctx, "r", "reviewer"); err != nil {
		t.Fatal(err)
	}
	msgs = relayOf(t, f)
	if last := msgs[len(msgs)-1]; last.Body != "@"+second+" left: it was ended." || last.Kind != relay.Notice {
		t.Errorf("ending it: %+v", last)
	}
	if _, err := f.svc.CloseReviewer(ctx, "r", second); err != nil {
		t.Fatal(err)
	}
	if again := relayOf(t, f); len(again) != len(msgs) {
		t.Errorf("closing a reviewer that isn't there posted %+v", again[len(msgs):])
	}
}

func TestAFailedStartLeavesNoNotices(t *testing.T) {
	ctx := context.Background()
	f, panes, worktree := trainsFixture(t, "cursor")
	panes.openErr = errors.New("tmux is gone")
	if _, err := f.svc.StartReview(ctx, ReviewRequest{ID: "r", Dir: worktree,
		Packet: review.Packet{Diffs: []review.FileDiff{{Path: "a", Text: "+changed\n"}}}}); err == nil {
		t.Fatal("the start didn't fail")
	}
	if err := f.svc.End(ctx, "r"); err != nil {
		t.Fatal(err)
	}
	if msgs := relayOf(t, f); len(msgs) != 0 {
		t.Errorf("a reviewer that never started: %+v", msgs)
	}
}

func TestAReviewerThatExitedLeavesWhenReplaced(t *testing.T) {
	f, panes, worktree := trainsFixture(t, "cursor")
	startReview(t, f, worktree)
	first := oneTrain(t, f).Handle
	panes.state = ReviewerState{}
	startReview(t, f, worktree)
	msgs := relayOf(t, f)
	if len(msgs) != 3 || msgs[1].Body != "@"+first+" left: a new review replaces it." {
		t.Errorf("replacing a reviewer that exited: %+v", msgs)
	}
}

func TestTheReviewerTakesThePrefixSet(t *testing.T) {
	for prefix, want := range map[string]string{"rev": "rev-", "": "reviewer-", "Bad Prefix": "reviewer-"} {
		f, _, worktree := trainsFixture(t, "cursor")
		f.svc.Settings = func() (settings.Settings, error) {
			return settings.Settings{Engines: f.engines, Agents: settings.Agents{Reviewer: &settings.Agent{Engine: "cursor", Prefix: prefix}}}, nil
		}
		startReview(t, f, worktree)
		if h := oneTrain(t, f).Handle; !strings.HasPrefix(h, want) || train.CheckHandle(h) != nil {
			t.Errorf("prefix %q gave the handle %q, want %s…", prefix, h, want)
		}
	}
}
