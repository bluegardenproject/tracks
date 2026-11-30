package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/internal/decision"
	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/track"
)

func TestDecisions(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "tracks.db"))
	for _, id := range []string{"a", "b"} {
		if err := s.AddTrack(ctx, track.Track{ID: id, Kind: track.Work, Name: id, Engine: "claude", CreatedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	at := time.UnixMilli(time.Now().UnixMilli())
	add := func(id, question string) decision.Decision {
		t.Helper()
		d, err := s.AddDecision(ctx, decision.Decision{Track: id, Asker: decision.AgentAsker, Question: question,
			Body: "Proposed.", Options: []string{"Approve", "Deny"},
			Refs: relay.Refs{PRs: []string{"https://github.com/acme/api/pull/283"}}, At: at})
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	merge, order, other := add("a", "Merge?"), add("a", "Order?"), add("b", "Other?")
	got, err := s.Decision(ctx, merge.ID)
	if err != nil || got.State != decision.Open || got.Question != "Merge?" || len(got.Options) != 2 ||
		got.Refs.PRs[0] != "https://github.com/acme/api/pull/283" || !got.At.Equal(at) || !got.SettledAt.IsZero() {
		t.Fatalf("Decision = %+v, %v", got, err)
	}
	if _, err := s.Decision(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Errorf("a missing decision: %v", err)
	}

	answered, err := s.AnswerDecision(ctx, merge.ID, decision.Answer{Option: "Approve", Reply: "Go."},
		&relay.Message{From: relay.UserHandle, To: relay.TrackHandle, Kind: relay.Answer, Body: "Decision #1"}, at)
	if err != nil || answered.State != decision.Answered || answered.Answer != "Approve" || answered.Reply != "Go." || answered.Message == 0 {
		t.Fatalf("AnswerDecision = %+v, %v", answered, err)
	}
	if m, err := s.RelayMessage(ctx, "a", answered.Message); err != nil || m.From != relay.UserHandle || m.Kind != relay.Answer {
		t.Errorf("the answer's message: %+v, %v", m, err)
	}
	if _, err := s.AnswerDecision(ctx, merge.ID, decision.Answer{Option: "Deny"}, nil, at); !errors.Is(err, ErrSettled) {
		t.Errorf("a second answer: %v, want ErrSettled", err)
	}
	if log, _ := s.RelayLog(ctx, "a"); len(log) != 1 {
		t.Errorf("the refused answer left a message: %+v", log)
	}

	if first, err := s.MarkReminded(ctx, order.ID, at); err != nil || !first {
		t.Errorf("the first reminder: %v, %v", first, err)
	}
	if again, err := s.MarkReminded(ctx, order.ID, at); err != nil || again {
		t.Errorf("a second reminder: %v, %v", again, err)
	}
	open, err := s.OpenDecisions(ctx)
	if err != nil || len(open) != 2 || open[0].ID != order.ID || open[1].ID != other.ID || open[0].RemindedAt.IsZero() {
		t.Errorf("OpenDecisions = %+v, %v", open, err)
	}
	if err := s.WithdrawDecision(ctx, order.ID, at); err != nil {
		t.Fatal(err)
	}
	if err := s.WithdrawDecision(ctx, order.ID, at); !errors.Is(err, ErrSettled) {
		t.Errorf("withdrawing twice: %v", err)
	}
	if n, err := s.CloseDecisions(ctx, "b", at); err != nil || n != 1 {
		t.Errorf("CloseDecisions = %d, %v", n, err)
	}
	all, err := s.TrackDecisions(ctx, "a", false)
	if err != nil || len(all) != 2 || all[1].State != decision.Withdrawn {
		t.Errorf("a's decisions: %+v, %v", all, err)
	}
	if open, err := s.TrackDecisions(ctx, "b", true); err != nil || len(open) != 0 {
		t.Errorf("b's open ones after closing: %+v, %v", open, err)
	}
	if err := s.DeleteTrack(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Decision(ctx, merge.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("a deleted track's decision: %v", err)
	}
}
