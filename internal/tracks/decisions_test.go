package tracks

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/internal/decision"
	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/settings"
	"github.com/bluegardenproject/tracks/internal/track"
)

func TestDecisionInbox(t *testing.T) {
	ctx := context.Background()
	f, _, _ := trainsFixture(t, "cursor")
	now := time.UnixMilli(1_790_000_000_000)
	f.svc.Now = func() time.Time { return now }
	var notices []Notice
	f.svc.Notify = func(n Notice) { notices = append(notices, n) }
	for _, tr := range []track.Track{
		{ID: "side", Kind: track.Work, Name: "side", Engine: "claude", Parent: "r", Side: "side-1"},
		{ID: "rev", Kind: track.Review, Name: "rev", Engine: "claude"},
	} {
		if err := f.store.AddTrack(ctx, tr); err != nil {
			t.Fatal(err)
		}
	}

	var problem Problem
	for id, why := range map[string]string{"side": "side track asks its main track", "rev": "review track doesn't ask", "gone": "gone"} {
		if _, err := f.svc.Decide(ctx, id, decision.Request{Question: "Merge?"}); !errors.As(err, &problem) || !strings.Contains(err.Error(), why) {
			t.Errorf("deciding on %s: %v, want a Problem saying %q", id, err, why)
		}
	}
	if _, err := f.svc.Decide(ctx, "r", decision.Request{Question: "Merge?", Refs: []string{"#12"}}); !errors.As(err, &problem) {
		t.Errorf("a #12 ref without the track's repo: %v, want a Problem", err)
	}

	d, err := f.svc.Decide(ctx, "r", decision.Request{Question: " Merge #283 first? ", Options: []string{"Approve", "Deny"},
		Refs: []string{"https://github.com/acme/api/pull/283"}})
	if err != nil || d.ID == 0 || d.Question != "Merge #283 first?" || d.Asker != decision.AgentAsker {
		t.Fatalf("Decide = %+v, %v", d, err)
	}
	if len(notices) != 1 || notices[0].Event != settings.NotifyDecision || !notices[0].Inbox || notices[0].Body != "Merge #283 first?" {
		t.Errorf("notices %+v, want one for the decision", notices)
	}
	listed, _, err := f.svc.Station(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range listed {
		if want := map[string]int{"r": 1}[l.ID]; l.Decisions != want {
			t.Errorf("%s's Station row counts %d decisions, want %d", l.ID, l.Decisions, want)
		}
	}

	// One reminder, an hour on, once.
	now = now.Add(59 * time.Minute)
	if err := f.svc.RemindDecisions(ctx); err != nil || len(notices) != 1 {
		t.Errorf("before the hour: %d notices, %v", len(notices), err)
	}
	now = now.Add(time.Minute)
	for range 2 {
		if err := f.svc.RemindDecisions(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(notices) != 2 || !strings.Contains(notices[1].Title, "still waits") {
		t.Errorf("notices %+v, want one reminder", notices)
	}

	if _, err := f.svc.AnswerDecision(ctx, "rev", d.ID, decision.Answer{Option: "Approve"}); !errors.As(err, &problem) {
		t.Errorf("answering through another track: %v", err)
	}
	if _, err := f.svc.AnswerDecision(ctx, "r", d.ID, decision.Answer{Option: "Maybe"}); !errors.As(err, &problem) {
		t.Errorf("an option it hasn't: %v", err)
	}
	answered, err := f.svc.AnswerDecision(ctx, "r", d.ID, decision.Answer{Option: "Approve", Reply: " Then #284. "})
	if err != nil || answered.State != decision.Answered || answered.Reply != "Then #284." {
		t.Fatalf("AnswerDecision = %+v, %v", answered, err)
	}
	unread, err := f.store.RelayUnread(ctx, "r", relay.TrackHandle)
	if err != nil || len(unread) != 1 || unread[0].From != relay.UserHandle || unread[0].Kind != relay.Answer ||
		!strings.Contains(unread[0].Body, "The user chose: Approve") || len(relay.Waiting(unread, 0)) != 1 {
		t.Errorf("the track's unread: %+v, %v; want the user's answer, waking its agent", unread, err)
	}
	if err := f.svc.WithdrawDecision(ctx, "r", d.ID); !errors.As(err, &problem) || !strings.Contains(err.Error(), "already answered") {
		t.Errorf("withdrawing an answered one: %v", err)
	}

	second, err := f.svc.Decide(ctx, "r", decision.Request{Question: "Rename it?"})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.WithdrawDecision(ctx, "r", 999); !errors.As(err, &problem) || !strings.Contains(err.Error(), "no decision #999") {
		t.Errorf("withdrawing a missing one: %v", err)
	}
	if err := f.svc.WithdrawDecision(ctx, "r", second.ID); err != nil {
		t.Fatal(err)
	}

	// Tracks' own: any kind of track, its answer to Answered, no message.
	var heard []decision.Decision
	f.svc.Answered = func(_ context.Context, d decision.Decision) { heard = append(heard, d) }
	own, err := f.svc.OpenDecision(ctx, "rev", "check", decision.Request{Question: "Run checks on this branch?", Options: []string{"Approve", "Deny"}})
	if err != nil || own.Asker != decision.TracksAsker || own.Topic != "check" {
		t.Fatalf("OpenDecision = %+v, %v", own, err)
	}
	if err := f.svc.WithdrawDecision(ctx, "rev", own.ID); !errors.As(err, &problem) {
		t.Errorf("the agent withdrew Tracks' decision: %v", err)
	}
	if p, err := f.svc.pending(ctx, "rev"); err != nil || len(p.Decisions) != 0 {
		t.Errorf("pending %+v, %v; Tracks' own decision isn't the agent's to hear of", p, err)
	}
	if _, err := f.svc.AnswerDecision(ctx, "rev", own.ID, decision.Answer{Option: "Deny"}); err != nil || len(heard) != 1 || heard[0].Answer != "Deny" {
		t.Errorf("Tracks' decision answered: %+v, %v", heard, err)
	}
	if log, _ := f.store.RelayLog(ctx, "rev"); len(log) != 0 {
		t.Errorf("Tracks' decision left messages: %+v", log)
	}

	// Ending the track closes what's open.
	third, err := f.svc.Decide(ctx, "r", decision.Request{Question: "Still there?"})
	if err != nil {
		t.Fatal(err)
	}
	if p, err := f.svc.pending(ctx, "r"); err != nil || len(p.Decisions) != 1 || p.Decisions[0] != third.ID {
		t.Errorf("pending = %+v, %v; want the open decision", p, err)
	}
	if err := f.svc.Report(ctx, "r", track.Ended); err != nil {
		t.Fatal(err)
	}
	if got, err := f.store.Decision(ctx, third.ID); err != nil || got.State != decision.Closed {
		t.Errorf("after the end: %+v, %v; want it closed", got, err)
	}
	if _, err := f.svc.OpenDecision(ctx, "r", "check", decision.Request{Question: "Late?"}); !errors.As(err, &problem) {
		t.Errorf("Tracks' decision on an ended track: %v, want a Problem", err)
	}
}
