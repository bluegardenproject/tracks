package tracks

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/relay"
)

func TestRelaySendReplyTo(t *testing.T) {
	ctx := context.Background()
	f, main, a, b := siblingsFixture(t)
	q, err := f.svc.RelaySend(ctx, a.ID, "track", relay.Question, "Which name?", relay.Fields{})
	if err != nil {
		t.Fatal(err)
	}
	peer, err := f.svc.RelaySend(ctx, a.ID, b.Side, relay.Question, "Who owns relay.go?", relay.Fields{})
	if err != nil {
		t.Fatal(err)
	}
	elsewhere, err := f.store.AddRelayMessage(ctx, b.ID, relay.Message{From: "reviewer-1", To: "track", Kind: relay.Question, Body: "?"})
	if err != nil {
		t.Fatal(err)
	}
	ans, err := f.svc.RelaySend(ctx, main.ID, a.Side, relay.Answer, "Call it reply_to.", relay.Fields{ReplyTo: q.ID})
	if err != nil {
		t.Fatal(err)
	}
	if ans.ReplyTo != q.ID {
		t.Errorf("the answer replies to %d, want %d", ans.ReplyTo, q.ID)
	}
	if kept, err := f.store.RelayMessage(ctx, main.ID, ans.ID); err != nil || kept.ReplyTo != q.ID {
		t.Errorf("as kept %+v, %v", kept, err)
	}
	if _, err := f.svc.RelaySend(ctx, main.ID, a.Side, relay.Answer, "Or answer_to.", relay.Fields{ReplyTo: q.ID}); err != nil {
		t.Errorf("a second answer to a question: %v", err)
	}
	if _, err := f.svc.RelaySend(ctx, b.ID, a.Side, relay.Answer, "I do.", relay.Fields{ReplyTo: peer.ID}); err != nil {
		t.Errorf("a side track answering another: %v", err)
	}
	var problem Problem
	for _, tc := range []struct {
		name, from, to string
		kind           relay.Kind
		replyTo        int64
		why            string
	}{
		{"a report", main.ID, a.Side, relay.Report, q.ID, "only an answer"},
		{"to the reviewer", main.ID, "reviewer", relay.Question, q.ID, "only an answer"},
		{"no such message", main.ID, a.Side, relay.Answer, 1 << 40, "no message"},
		{"a negative number", main.ID, a.Side, relay.Answer, -1, "isn't a message's number"},
		{"another relay's question", main.ID, a.Side, relay.Answer, elsewhere.ID, "no message"},
		{"someone else's question", b.ID, a.Side, relay.Answer, q.ID, "asked @track"},
		{"to someone else than the asker", main.ID, b.Side, relay.Answer, q.ID, "--to " + a.Side},
		{"an answer", a.ID, "track", relay.Answer, ans.ID, "not a question or a report"},
	} {
		_, err := f.svc.RelaySend(ctx, tc.from, tc.to, tc.kind, "Hm.", relay.Fields{ReplyTo: tc.replyTo})
		if !errors.As(err, &problem) || !strings.Contains(err.Error(), tc.why) {
			t.Errorf("%s: %v, want a Problem saying %q", tc.name, err, tc.why)
		}
	}
}

// A report holds the questions its author leaves open: the main track
// answers it by its number, to the side track that sent it.
func TestRelaySendReplyToAReport(t *testing.T) {
	ctx := context.Background()
	f, main, a, b := siblingsFixture(t)
	report, err := f.svc.RelaySend(ctx, a.ID, "track", relay.Report, "Done.\n\nOpen questions: which name?", relay.Fields{})
	if err != nil {
		t.Fatal(err)
	}
	ans, err := f.svc.RelaySend(ctx, main.ID, a.Side, relay.Answer, "Call it reply_to.", relay.Fields{ReplyTo: report.ID})
	if err != nil {
		t.Fatalf("answering a report: %v", err)
	}
	if kept, err := f.store.RelayMessage(ctx, main.ID, ans.ID); err != nil || kept.ReplyTo != report.ID || kept.To != a.Side {
		t.Errorf("the answer as kept %+v, %v; want it to reply to the report, sent to its author", kept, err)
	}
	var problem Problem
	for _, tc := range []struct {
		name, from, to string
		kind           relay.Kind
		why            string
	}{
		{"to someone else than its author", main.ID, b.Side, relay.Answer, "--to " + a.Side},
		{"as anything but an answer", main.ID, a.Side, relay.Question, "only an answer"},
		{"by its author", a.ID, "track", relay.Answer, "asked @track"},
	} {
		_, err := f.svc.RelaySend(ctx, tc.from, tc.to, tc.kind, "Hm.", relay.Fields{ReplyTo: report.ID})
		if !errors.As(err, &problem) || !strings.Contains(err.Error(), tc.why) {
			t.Errorf("%s: %v, want a Problem saying %q", tc.name, err, tc.why)
		}
	}
}
