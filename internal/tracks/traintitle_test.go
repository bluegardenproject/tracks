package tracks

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/relay"
)

const namedManifestYAML = "protocol: 1.3\ndisplay_name: Acme Logs\n" + `name: datadog
engines: [claude]
components:
  - kind: train
    name: investigate
    lifecycle: one-shot
    permissions: read
    brief: briefs/investigate.md
    requires_mcp: [datadog]
    defaults: { engine: claude, model: sonnet }
    relay:
      sends: [report]
      reads: true
`

func titleFixture(t *testing.T, manifest string) *fixture {
	t.Helper()
	f, _, _, _ := twoTargets(t, "claude")
	installTestPlugin(t, f, manifest, "Brief.", true)
	f.svc.ListMCP = func(context.Context, string) ([]agents.MCPServer, error) {
		return []agents.MCPServer{{Name: "claude.ai Datadog", Status: "✔ Connected", State: agents.MCPReady}}, nil
	}
	return f
}

func startTitled(t *testing.T, f *fixture, title string) string {
	t.Helper()
	got, err := f.svc.StartTrain(context.Background(), TrainStartRequest{ID: "r", Kind: "datadog/investigate", Task: "Look.", Title: title})
	if err != nil {
		t.Fatalf("StartTrain %q: %v", title, err)
	}
	return got.Handle
}

func TestPluginTrainHandleFromTitle(t *testing.T) {
	ctx := context.Background()
	f := titleFixture(t, namedManifestYAML)
	handles := []string{
		startTitled(t, f, "daily errors"),
		startTitled(t, f, "Daily   Errors"),
		startTitled(t, f, "ABC-123 bug report"),
		startTitled(t, f, ""),
		startTitled(t, f, "日本語"),
		startTitled(t, f, "12345 bug"),
		startTitled(t, f, "track"),
	}
	want := []string{"daily-errors", "daily-errors-2", "abc-123-bug-report", "investigate-1", "investigate-2", "investigate-12345-bug", "track-2"}
	if strings.Join(handles, " ") != strings.Join(want, " ") {
		t.Errorf("handles %v, want %v", handles, want)
	}
	listed, err := f.svc.Trains(ctx, "r")
	if err != nil {
		t.Fatal(err)
	}
	labels := map[string]string{}
	for _, tr := range listed {
		labels[tr.Handle] = tr.Label()
	}
	for handle, label := range map[string]string{
		"daily-errors":       "[Acme Logs] daily errors",
		"daily-errors-2":     "[Acme Logs] Daily   Errors",
		"abc-123-bug-report": "[Acme Logs] ABC-123 bug report",
		"investigate-1":      "[Acme Logs] investigate-1",
		"investigate-2":      "[Acme Logs] 日本語",
	} {
		if labels[handle] != label {
			t.Errorf("label of %s = %q, want %q", handle, labels[handle], label)
		}
	}
}

func TestPluginTrainWithoutDisplayNameIsLabelledByPluginName(t *testing.T) {
	f := titleFixture(t, datadogManifestYAML)
	handle := startTitled(t, f, "daily errors")
	listed, err := f.svc.Trains(context.Background(), "r")
	if err != nil || len(listed) != 1 || listed[0].Handle != handle || listed[0].Label() != "[datadog] daily errors" {
		t.Errorf("trains %+v, %v", listed, err)
	}
}

func TestPluginTrainTitleIsChecked(t *testing.T) {
	f := titleFixture(t, namedManifestYAML)
	for _, title := range []string{strings.Repeat("x", 61), "two\nlines"} {
		_, err := f.svc.StartTrain(context.Background(), TrainStartRequest{ID: "r", Kind: "datadog/investigate", Task: "Look.", Title: title})
		var p Problem
		if !errors.As(err, &p) {
			t.Errorf("title %q: %v, want a problem", title, err)
		}
	}
	if listed, _ := f.svc.Trains(context.Background(), "r"); len(listed) != 0 {
		t.Errorf("a rejected title started %d trains", len(listed))
	}
	if recs, _ := f.store.Trains(context.Background(), "r"); len(recs) != 0 {
		t.Errorf("a rejected title left records: %+v", recs)
	}
}

func TestAnEndedTrainsHandleIsNotGivenAgain(t *testing.T) {
	ctx := context.Background()
	f := titleFixture(t, namedManifestYAML)
	first := startTitled(t, f, "daily errors")
	if _, err := f.svc.EndTrain(ctx, "r", first); err != nil {
		t.Fatal(err)
	}
	if listed, _ := f.svc.Trains(ctx, "r"); len(listed) != 0 {
		t.Fatalf("still listed after ending: %+v", listed)
	}
	if again := startTitled(t, f, "daily errors"); again != "daily-errors-2" {
		t.Errorf("a new train got %q, want daily-errors-2", again)
	}
	numbered := startTitled(t, f, "")
	if _, err := f.svc.EndTrain(ctx, "r", numbered); err != nil {
		t.Fatal(err)
	}
	if again := startTitled(t, f, ""); again == numbered {
		t.Errorf("a new untitled train got the ended %q", again)
	}
}

func TestRelayHistoryKeepsHandlesTaken(t *testing.T) {
	ctx := context.Background()
	f := titleFixture(t, namedManifestYAML)
	for _, m := range []relay.Message{
		{From: "daily-errors", To: relay.TrackHandle, Kind: relay.Report, Body: "Done."},
		{From: relay.TrackHandle, To: "slow-checkout", Kind: relay.Question, Body: "Why?"},
		{From: relay.TracksHandle, Kind: relay.Notice, Body: "@investigate-1 joined: datadog/investigate on Claude Code (sonnet)."},
	} {
		if _, err := f.store.AddRelayMessage(ctx, "r", m); err != nil {
			t.Fatal(err)
		}
	}
	got := []string{startTitled(t, f, "daily errors"), startTitled(t, f, "slow checkout"), startTitled(t, f, "")}
	want := []string{"daily-errors-2", "slow-checkout-2", "investigate-2"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("handles %v, want %v", got, want)
	}
}

func TestTheLabelsOutliveTheTrainsAndTheManifest(t *testing.T) {
	ctx := context.Background()
	f := titleFixture(t, namedManifestYAML)
	handle := startTitled(t, f, "daily errors")
	who, err := f.svc.RelayWho(ctx, "r")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range who {
		if m.Handle == handle {
			found = true
			if m.Label != "[Acme Logs] daily errors" {
				t.Errorf("who label %q", m.Label)
			}
		} else if m.Label != "" {
			t.Errorf("%s has the label %q", m.Handle, m.Label)
		}
	}
	if !found {
		t.Fatalf("%s isn't on the relay: %+v", handle, who)
	}
	if _, err := f.svc.EndTrain(ctx, "r", handle); err != nil {
		t.Fatal(err)
	}
	log, err := f.svc.RelayStation(ctx, "r")
	if err != nil || log.Labels[handle] != "[Acme Logs] daily errors" {
		t.Errorf("station labels %+v, %v", log.Labels, err)
	}
}
