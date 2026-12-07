package tracks

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/track"
)

// followUpFixture is track r with a plugin train that reported, and a
// clock the test moves.
func followUpFixture(t *testing.T) (f *fixture, panes *fakeReviewers, handle string, now *time.Time) {
	t.Helper()
	ctx := context.Background()
	f, panes, _, _ = twoTargets(t, "claude")
	installTestPlugin(t, f, datadogManifestYAML, "Brief.", true)
	f.svc.ListMCP = func(context.Context, string) ([]agents.MCPServer, error) {
		return []agents.MCPServer{{Name: "claude.ai Datadog", Status: "✔ Connected", State: agents.MCPReady}}, nil
	}
	clock := time.Unix(1_800_000_000, 0)
	f.svc.Now = func() time.Time { return clock }
	started, err := f.svc.StartTrain(ctx, TrainStartRequest{ID: "r", Kind: "datadog/investigate", Task: "Check 500s"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.TrainRelaySend(ctx, "r", started.Handle, "track", relay.Report, "Root cause: A.", relay.Fields{Outcome: relay.Done}); err != nil {
		t.Fatal(err)
	}
	return f, panes, started.Handle, &clock
}

func followUp(t *testing.T, f *fixture, handle, body string) relay.Message {
	t.Helper()
	m, err := f.svc.RelaySend(context.Background(), "r", handle, relay.FollowUp, body, relay.Fields{})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func trainOf(t *testing.T, f *fixture, handle string) (tr struct {
	Status, Outcome track.Status
}) {
	t.Helper()
	trains, err := f.svc.Trains(context.Background(), "r")
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range trains {
		if x.Handle == handle {
			tr.Status, tr.Outcome = x.Status, x.Outcome
			return tr
		}
	}
	t.Fatalf("no train %s in %+v", handle, trains)
	return tr
}

func TestFollowUpWakesAnIdleTrain(t *testing.T) {
	ctx := context.Background()
	f, panes, handle, now := followUpFixture(t)
	if got := trainOf(t, f, handle); got.Status != track.Done {
		t.Fatalf("a train that reported is %+v, want done", got)
	}
	followUp(t, f, handle, "Check auth too.")
	if err := f.svc.Deliver(ctx); err != nil || len(panes.typed) != 0 {
		t.Fatalf("typed %v, %v for a message younger than the grace", panes.typed, err)
	}
	*now = now.Add(pointerGrace)
	if err := f.svc.Deliver(ctx); err != nil {
		t.Fatal(err)
	}
	want := panes.state.Pane + " 1 message from @track on the relay: read it with the `relay_read` tool."
	if len(panes.typed) != 1 || panes.typed[0] != want {
		t.Fatalf("typed %q, want %q", panes.typed, want)
	}
	got := trainOf(t, f, handle)
	if got.Status != track.Active || got.Outcome.ID != "" {
		t.Errorf("a woken train is %+v, want working with no outcome", got)
	}
	if exists(filepath.Join(f.svc.trainDir("r", handle), "report.md")) {
		t.Error("the last report stays after the train woke")
	}

	// Pointed to once, and held while it works.
	if err := f.svc.Deliver(ctx); err != nil || len(panes.typed) != 1 {
		t.Fatalf("typed %q again, %v", panes.typed, err)
	}
	followUp(t, f, handle, "And latency.")
	*now = now.Add(pointerGrace)
	if err := f.svc.Deliver(ctx); err != nil || len(panes.typed) != 1 {
		t.Fatalf("a working train was pointed to: %q, %v", panes.typed, err)
	}

	// Its next report replaces the last, on the same handle, and the
	// message that waited goes once it's idle again.
	if _, err := f.svc.TrainRelaySend(ctx, "r", handle, "track", relay.Report, "Also B.", relay.Fields{Outcome: relay.Blocked}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(f.svc.trainDir("r", handle), "report.md")); string(b) != "Also B." {
		t.Errorf("report.md = %q, want the new report", b)
	}
	if got := trainOf(t, f, handle); got.Status != track.Done {
		t.Errorf("after its next report the train is %+v, want done", got)
	}
	if err := f.svc.Deliver(ctx); err != nil || len(panes.typed) != 2 {
		t.Fatalf("typed %q, %v; want the second pointer", panes.typed, err)
	}
}

func TestFollowUpHeldWhileTheUserIsInItsPane(t *testing.T) {
	ctx := context.Background()
	f, panes, handle, now := followUpFixture(t)
	followUp(t, f, handle, "Check auth too.")
	*now = now.Add(pointerGrace)
	panes.state.Attached = true
	if err := f.svc.Deliver(ctx); err != nil || len(panes.typed) != 0 {
		t.Fatalf("typed %q, %v into a pane the user has open", panes.typed, err)
	}
	if !exists(filepath.Join(f.svc.trainDir("r", handle), "report.md")) {
		t.Error("a held train lost its report")
	}
	panes.state.Attached = false
	if err := f.svc.Deliver(ctx); err != nil || len(panes.typed) != 1 {
		t.Fatalf("typed %q, %v once the user left", panes.typed, err)
	}
}

func TestFollowUpWaitsForATrainStillWorking(t *testing.T) {
	ctx := context.Background()
	f, panes, _, now := followUpFixture(t)
	second, err := f.svc.StartTrain(ctx, TrainStartRequest{ID: "r", Kind: "datadog/investigate", Task: "Check latency"})
	if err != nil {
		t.Fatal(err)
	}
	followUp(t, f, second.Handle, "Also check auth.")
	*now = now.Add(pointerGrace)
	if err := f.svc.Deliver(ctx); err != nil || len(panes.typed) != 0 {
		t.Fatalf("typed %q, %v into a train that hasn't reported", panes.typed, err)
	}
	if _, err := f.svc.TrainRelaySend(ctx, "r", second.Handle, "track", relay.Report, "Done.", relay.Fields{}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Deliver(ctx); err != nil || len(panes.typed) != 1 || !strings.HasPrefix(panes.typed[0], panes.state.Pane+" ") {
		t.Fatalf("typed %q, %v; want the second train's pointer once it reported", panes.typed, err)
	}
}

func TestFollowUpToATrainThatIsGone(t *testing.T) {
	ctx := context.Background()
	f, panes, handle, _ := followUpFixture(t)
	var p Problem

	panes.state.Exited = true
	if _, err := f.svc.RelaySend(ctx, "r", handle, relay.FollowUp, "Hello?", relay.Fields{}); !errors.As(err, &p) || !strings.Contains(err.Error(), "tracks train start") {
		t.Errorf("a message to a train whose agent exited: %v, want a Problem suggesting a new train", err)
	}
	panes.state.Exited = false

	if _, err := f.svc.EndTrain(ctx, "r", handle); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.RelaySend(ctx, "r", handle, relay.FollowUp, "Hello?", relay.Fields{}); !errors.As(err, &p) || !strings.Contains(err.Error(), "tracks train start") {
		t.Errorf("a message to a train whose pane is gone: %v, want a Problem suggesting a new train", err)
	}
}

func TestOnlyTheTrackSendsFollowUps(t *testing.T) {
	ctx := context.Background()
	f, _, handle, _ := followUpFixture(t)
	var p Problem
	if _, err := f.svc.TrainRelaySend(ctx, "r", handle, "track", relay.FollowUp, "Hm.", relay.Fields{}); !errors.As(err, &p) {
		t.Errorf("a train's message to the track: %v, want a Problem", err)
	}
}
