package tracks

import (
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/internal/hooks"
	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/trackwin"
)

func cursorInbox(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	if err := f.store.AddTrack(t.Context(), track.Track{ID: "a", Name: "a", Kind: track.Work, Engine: "cursor", Session: "chat"}); err != nil {
		t.Fatal(err)
	}
	f.windows.windows = append(f.windows.windows, trackwin.Info{Window: "@a", Track: "a", Name: "a"})
	post(t, f, relay.Message{From: "reviewer-1", To: "track", Kind: relay.Report, Body: "Private report", At: f.svc.now().Add(-time.Minute)})
	return f
}

func TestCursorHintOnceUntilNewMail(t *testing.T) {
	ctx := t.Context()
	f := cursorInbox(t)
	f.svc.SetTurn(ctx, "a", hooks.TurnStart)
	post(t, f, relay.Message{From: relay.TracksHandle, Kind: relay.Notice, Body: "Joined", At: f.svc.now()})
	post(t, f, relay.Message{From: "track", To: "reviewer-1", Kind: relay.Question, Body: "Why?", At: f.svc.now()})
	for _, id := range []string{"", "other"} {
		if got, err := f.svc.CursorRelayHint(ctx, "a", id); err != nil || got != "" {
			t.Fatalf("chat %q: %q, %v", id, got, err)
		}
	}
	results := make(chan string, 8)
	for range cap(results) {
		go func() {
			h, err := f.svc.CursorRelayHint(ctx, "a", "chat")
			if err != nil {
				t.Error(err)
			}
			results <- h
		}()
	}
	var got string
	for range cap(results) {
		got += <-results
	}
	if got != "1 message from @reviewer-1 on the relay: run `tracks relay read`." {
		t.Fatalf("parallel hooks returned %q", got)
	}
	post(t, f, relay.Message{From: "side-1", To: "track", Kind: relay.Question, Body: "Private question", At: f.svc.now()})
	if h, err := f.svc.CursorRelayHint(ctx, "a", "chat"); err != nil || h != "1 message from @side-1 on the relay: run `tracks relay read`." {
		t.Fatalf("new mail: %q, %v", h, err)
	}
	msgs, err := f.svc.RelayRead(ctx, "a", relay.TrackHandle)
	if err != nil || len(msgs) != 3 || msgs[0].Body != "Private report" || msgs[2].Body != "Private question" {
		t.Fatalf("read after hints: %+v, %v", msgs, err)
	}
	f.svc.SetTurn(ctx, "a", hooks.TurnEnd)
	if got := deliver(t, f); len(got) != 0 {
		t.Fatalf("pasted after read: %v", got)
	}
}

func TestCursorHintDoesNotReplaceIdleDelivery(t *testing.T) {
	ctx := t.Context()
	f := cursorInbox(t)
	h, err := f.svc.CursorRelayHint(ctx, "a", "chat")
	if err != nil || h == "" {
		t.Fatalf("after restart: %q, %v", h, err)
	}
	if got := deliver(t, f); len(got) != 0 {
		t.Fatalf("pasted during turn: %v", got)
	}
	f.svc.SetTurn(ctx, "a", hooks.TurnEnd)
	if got, err := f.svc.CursorRelayHint(ctx, "a", "chat"); err != nil || got != "" {
		t.Fatalf("idle: %q, %v", got, err)
	}
	if got := deliver(t, f); len(got) != 1 || got[0] != "@a "+h {
		t.Fatalf("idle fallback: %v", got)
	}
	f.svc.SetTurn(ctx, "a", hooks.TurnStart)
	if got, err := f.svc.CursorRelayHint(ctx, "a", "chat"); err != nil || got != "" {
		t.Fatalf("after paste: %q, %v", got, err)
	}
}
