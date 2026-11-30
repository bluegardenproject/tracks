package tracks

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/decision"
	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/side"
	"github.com/bluegardenproject/tracks/internal/track"
)

func TestUnanswered(t *testing.T) {
	ctx := context.Background()
	f, main, a, b := siblingsFixture(t)
	qa, err := f.svc.RelaySend(ctx, a.ID, "track", relay.Question, "Which name?", relay.Fields{})
	if err != nil {
		t.Fatal(err)
	}
	qb, err := f.svc.RelaySend(ctx, b.ID, "track", relay.Question, "Which file?", relay.Fields{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.RelaySend(ctx, main.ID, b.Side, relay.Answer, "relay.go.", relay.Fields{ReplyTo: qb.ID}); err != nil {
		t.Fatal(err)
	}
	got, err := f.svc.Unanswered(ctx, main.ID)
	if want := []side.Question{{ID: qa.ID, Handle: a.Side}}; err != nil || !slices.Equal(got, want) {
		t.Errorf("Unanswered = %v, %v; want %v", got, err, want)
	}
	if got, err := f.svc.Unanswered(ctx, a.ID); err != nil || got != nil {
		t.Errorf("a side track's Unanswered = %v, %v; want none", got, err)
	}
	if err := f.svc.Report(ctx, a.ID, track.Ended); err != nil {
		t.Fatal(err)
	}
	if got, err := f.svc.Unanswered(ctx, main.ID); err != nil || got != nil {
		t.Errorf("Unanswered with the asker ended = %v, %v; want none", got, err)
	}
}

// reopenAll closes every window, as Tracks closing does, then has the
// daemon interrupt and reopen the tracks and tell them what waits.
func reopenAll(t *testing.T, f *fixture) []string {
	t.Helper()
	ctx := context.Background()
	f.windows.windows = nil
	if _, err := f.svc.Interrupt(ctx); err != nil {
		t.Fatal(err)
	}
	reopened, err := f.svc.Reopen(ctx, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range reopened {
		if r.Error != "" {
			t.Fatalf("reopening %s: %s", r.Name, r.Error)
		}
	}
	told, err := f.svc.TellReopened(ctx, reopened)
	if err != nil {
		t.Fatal(err)
	}
	return told
}

func TestTellReopened(t *testing.T) {
	ctx := context.Background()
	f, main, a, b := siblingsFixture(t)
	plain, err := f.svc.Create(ctx, Request{Kind: track.Work, Name: "plain", Repos: []string{"api"}, Prompt: "Alone"}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	q1, err := f.svc.RelaySend(ctx, a.ID, "track", relay.Question, "Which name?", relay.Fields{})
	if err != nil {
		t.Fatal(err)
	}
	q2, err := f.svc.RelaySend(ctx, a.ID, "track", relay.Question, "Which file?", relay.Fields{})
	if err != nil {
		t.Fatal(err)
	}
	qb, err := f.svc.RelaySend(ctx, b.ID, "track", relay.Question, "Squash?", relay.Fields{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.RelaySend(ctx, main.ID, b.Side, relay.Answer, "Yes.", relay.Fields{ReplyTo: qb.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.RelaySend(ctx, a.ID, b.Side, relay.Question, "Yours?", relay.Fields{}); err != nil {
		t.Fatal(err)
	}
	// The daemon restarted, as after an upgrade: the windows stayed, so
	// nothing was interrupted or reopened, and no one hears anything.
	if told, err := f.svc.TellReopened(ctx, nil); err != nil || told != nil {
		t.Errorf("TellReopened(nothing) = %q, %v", told, err)
	}
	for _, id := range []string{main.ID, a.ID, b.ID, plain.Track.ID} {
		if _, err := f.svc.RelayRead(ctx, id, relay.TrackHandle); err != nil {
			t.Fatal(err)
		}
	}

	if told := reopenAll(t, f); !slices.Equal(told, []string{main.Name}) {
		t.Errorf("told %q, want the main track alone", told)
	}
	unread, err := f.store.RelayUnread(ctx, main.ID, relay.TrackHandle)
	if err != nil {
		t.Fatal(err)
	}
	var events []relay.Message
	for _, m := range unread {
		if m.From == relay.TracksHandle && m.Kind == relay.Event {
			events = append(events, m)
		}
	}
	want := fmt.Sprintf("@%s waits for your answers to #%d, #%d.", a.Side, q1.ID, q2.ID)
	if len(events) != 1 || !strings.Contains(events[0].Body, want) || strings.Contains(events[0].Body, b.Side) ||
		events[0].To != relay.TrackHandle || events[0].Outcome != relay.NeedsInput {
		t.Fatalf("the main track's events %+v; want one saying %q", events, want)
	}
	if waiting := relay.Waiting(unread, 0); !slices.Contains(waiting, events[0].ID) {
		t.Errorf("the event doesn't wake the main track: waiting %v", waiting)
	}
	for _, id := range []string{a.ID, b.ID, plain.Track.ID} {
		msgs, err := f.store.RelayUnread(ctx, id, relay.TrackHandle)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range msgs {
			if m.Kind == relay.Event {
				t.Errorf("track %s was told %+v", id, m)
			}
		}
	}

	// Answered, nothing is open: the next restart sends nothing.
	for _, q := range []int64{q1.ID, q2.ID} {
		if _, err := f.svc.RelaySend(ctx, main.ID, a.Side, relay.Answer, "This.", relay.Fields{ReplyTo: q}); err != nil {
			t.Fatal(err)
		}
	}
	if told := reopenAll(t, f); told != nil {
		t.Errorf("with nothing open, told %q", told)
	}
}

func TestTellReopenedNamesTheDecisions(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	plain, err := f.svc.Create(ctx, Request{Kind: track.Work, Name: "plain", Repos: []string{"api"}, Prompt: "Alone"}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	d, err := f.svc.Decide(ctx, plain.Track.ID, decision.Request{Question: "Ship it?"})
	if err != nil {
		t.Fatal(err)
	}
	if told := reopenAll(t, f); !slices.Equal(told, []string{plain.Track.Name}) {
		t.Errorf("told %q, want the plain Work track", told)
	}
	unread, err := f.store.RelayUnread(ctx, plain.Track.ID, relay.TrackHandle)
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("the user hasn't answered decision #%d yet", d.ID)
	if len(unread) == 0 || !strings.Contains(unread[len(unread)-1].Body, want) {
		t.Errorf("unread %+v; want an event saying %q", unread, want)
	}
	// Answered, nothing waits: the next restart says nothing.
	if _, err := f.svc.AnswerDecision(ctx, plain.Track.ID, d.ID, decision.Answer{Reply: "Yes."}); err != nil {
		t.Fatal(err)
	}
	if told := reopenAll(t, f); told != nil {
		t.Errorf("told %q after the answer, want no one", told)
	}
}
