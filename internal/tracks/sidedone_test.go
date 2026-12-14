package tracks

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/settings"
	"github.com/bluegardenproject/tracks/internal/track"
)

func TestASideTrackWithoutAPRReportsDone(t *testing.T) {
	ctx := context.Background()
	report := func(f *fixture, st track.Track, outcome relay.Outcome) {
		t.Helper()
		if _, err := f.svc.RelaySend(ctx, st.ID, "@track", relay.Report, "Findings.", relay.Fields{Outcome: outcome}); err != nil {
			t.Fatal(err)
		}
	}
	open := func(f *fixture, st track.Track) bool {
		now, err := f.store.Track(ctx, st.ID)
		if err != nil {
			t.Fatal(err)
		}
		return now.Open()
	}

	t.Run("done ends it", func(t *testing.T) {
		f, main, st := sideFixture(t)
		report(f, st, relay.Done)
		if open(f, st) {
			t.Error("the side track is open after its done report")
		}
		want := "notice: @" + st.Side + ", side track relay-store: it reported done with no pull request. Tracks ended the side track."
		if got := relayFrom(t, f, main.ID, relay.TracksHandle); !slices.Contains(got, want) {
			t.Errorf("the main track's relay from Tracks: %q; want %q", got, want)
		}
		if got := relayFrom(t, f, main.ID, st.Side); len(got) != 1 || !strings.HasPrefix(got[0], "report: Findings.") {
			t.Errorf("the main track's relay from the side track: %q; want its report", got)
		}
	})
	t.Run("other outcomes don't", func(t *testing.T) {
		for _, o := range []relay.Outcome{relay.Pass, relay.Blocked, relay.NeedsInput, ""} {
			f, _, st := sideFixture(t)
			report(f, st, o)
			if !open(f, st) {
				t.Errorf("a report with outcome %q ended the side track", o)
			}
		}
	})
	t.Run("a question waits", func(t *testing.T) {
		f, main, st := sideFixture(t)
		if _, err := f.svc.RelaySend(ctx, st.ID, "@track", relay.Question, "Which cache?", relay.Fields{}); err != nil {
			t.Fatal(err)
		}
		report(f, st, relay.Done)
		if !open(f, st) {
			t.Error("the side track ended with a question unanswered")
		}
		msgs, _ := f.store.RelayLog(ctx, main.ID)
		var q int64
		for _, m := range msgs {
			if m.Kind == relay.Question {
				q = m.ID
			}
		}
		if _, err := f.svc.RelaySend(ctx, main.ID, st.Side, relay.Answer, "The LRU.", relay.Fields{ReplyTo: q}); err != nil {
			t.Fatal(err)
		}
		report(f, st, relay.Done)
		if open(f, st) {
			t.Error("the side track is open after its question was answered and it reported done")
		}
	})
	t.Run("it owns a PR", func(t *testing.T) {
		f, _, st, _, _ := sidePRFixture(t)
		report(f, st, relay.Done)
		if !open(f, st) {
			t.Error("a side track with a PR ended on its report: its merge ends it")
		}
	})
	t.Run("the switch is off", func(t *testing.T) {
		f, _, st := sideFixture(t)
		off := false
		f.svc.Settings = func() (settings.Settings, error) {
			return settings.Settings{GitHub: settings.GitHub{EndOnMerge: &off}}, nil
		}
		report(f, st, relay.Done)
		if !open(f, st) {
			t.Error("the side track ended with the switch off")
		}
	})
	t.Run("its main track ended", func(t *testing.T) {
		f, main, st := sideFixture(t)
		if err := f.store.SetState(ctx, main.ID, main.State.Apply(track.Ended, f.svc.now())); err != nil {
			t.Fatal(err)
		}
		report(f, st, relay.Done)
		if !open(f, st) {
			t.Error("the side track ended with no main track to hear it")
		}
	})
}
