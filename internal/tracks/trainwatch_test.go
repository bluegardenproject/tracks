package tracks

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/episode"
	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/train"
)

const trustScreen = " Quick safety check: Is this a project you created or one you trust?\n ❯ No, exit\n   Yes, I trust this folder"

type trainWatch struct {
	t     *testing.T
	f     *fixture
	panes *fakeReviewers
	api   string
	now   time.Time
}

// trainWatchFixture is track r with the Datadog plugin installed, on a
// clock the test moves.
func trainWatchFixture(t *testing.T) *trainWatch {
	t.Helper()
	f, panes, api, _ := twoTargets(t, "claude")
	installTestPlugin(t, f, datadogManifestYAML, "Brief.", true)
	f.svc.ListMCP = func(context.Context, string) ([]agents.MCPServer, error) {
		return []agents.MCPServer{
			{Name: "figma", Status: "✔ Connected", State: agents.MCPReady},
			{Name: "claude.ai Datadog", Status: "✔ Connected", State: agents.MCPReady},
			{Name: "claude.ai Slack", Status: "✔ Connected", State: agents.MCPReady},
		}, nil
	}
	w := &trainWatch{t: t, f: f, panes: panes, api: api, now: time.UnixMilli(1_790_000_000_000)}
	f.svc.Now = func() time.Time { return w.now }
	w.events()
	return w
}

func (w *trainWatch) start(task string) string {
	w.t.Helper()
	st, err := w.f.svc.StartTrain(context.Background(), TrainStartRequest{ID: "r", Kind: "datadog/investigate", Task: task})
	if err != nil {
		w.t.Fatal(err)
	}
	return st.Handle
}

// events are the events Tracks posted on r's relay since the last call.
func (w *trainWatch) events() []relay.Message {
	w.t.Helper()
	msgs, err := w.f.svc.RelayRead(context.Background(), "r", relay.TrackHandle)
	if err != nil {
		w.t.Fatal(err)
	}
	var out []relay.Message
	for _, m := range msgs {
		if m.Kind == relay.Event && m.From == relay.TracksHandle {
			out = append(out, m)
		}
	}
	return out
}

// step moves the clock by d, syncs the trains, and returns the new events.
func (w *trainWatch) step(d time.Duration) []relay.Message {
	w.t.Helper()
	w.now = w.now.Add(d)
	if err := w.f.svc.SyncTrains(context.Background()); err != nil {
		w.t.Fatal(err)
	}
	return w.events()
}

// exit makes train handle's agent exit, its pane staying.
func (w *trainWatch) exit(handle string) {
	w.t.Helper()
	if w.panes.state.Handle == handle {
		w.panes.state.Exited = true
		return
	}
	for i := range w.panes.more {
		if w.panes.more[i].Handle == handle {
			w.panes.more[i].Exited = true
			return
		}
	}
	w.t.Fatalf("no train %s", handle)
}

func TestWatchTrainsTellsTheTrackOfAPrompt(t *testing.T) {
	w := trainWatchFixture(t)
	h := w.start("Check 500s")
	if got := w.step(0); len(got) != 0 {
		t.Fatalf("a train working: %+v; want no event", got)
	}
	w.panes.screen = trustScreen
	if got := w.step(0); len(got) != 0 {
		t.Errorf("a prompt just opened: %+v; want no event yet", got)
	}
	if got := w.step(50 * time.Second); len(got) != 0 {
		t.Errorf("a prompt waited 50s: %+v; want no event yet", got)
	}
	// A flicker starts the wait over: only an unbroken minute tells.
	w.panes.screen = ""
	w.step(time.Second)
	w.panes.screen = trustScreen
	w.step(0)
	if got := w.step(50 * time.Second); len(got) != 0 {
		t.Errorf("the prompt back for 50s: %+v; want no event yet", got)
	}
	got := w.step(episode.Wait - 50*time.Second)
	if len(got) != 1 || got[0].To != relay.TrackHandle || got[0].Outcome != relay.NeedsInput {
		t.Fatalf("a prompt waited a minute: %+v; want one event to @track, needs-input", got)
	}
	for _, want := range []string{"@" + h, "tell the user", "tracks train end " + h} {
		if !strings.Contains(got[0].Body, want) {
			t.Errorf("the event %q lacks %q", got[0].Body, want)
		}
	}
	for _, d := range []time.Duration{0, time.Second, time.Hour} {
		if got := w.step(d); len(got) != 0 {
			t.Errorf("waiting on, %s later: %+v; want no second event", d, got)
		}
	}

	w.panes.screen = ""
	w.step(time.Second)
	w.exit(h)
	got = w.step(time.Second)
	if len(got) != 1 || got[0].Outcome != "" || !strings.Contains(got[0].Body, "agent exited without a report") ||
		!strings.Contains(got[0].Body, "tracks train start datadog/investigate") || !strings.Contains(got[0].Body, "tracks train end "+h) {
		t.Fatalf("its agent exited: %+v; want one event with how to end it and start another", got)
	}
	if got := w.step(time.Hour); len(got) != 0 {
		t.Errorf("exited on: %+v; want no second event", got)
	}
}

func TestWatchTrainsTellsOfAFastFailure(t *testing.T) {
	w := trainWatchFixture(t)
	if got := w.step(0); len(got) != 0 {
		t.Fatalf("no trains: %+v", got)
	}
	h := w.start("Check 500s")
	w.exit(h)
	if got := w.step(time.Second); len(got) != 1 || !strings.Contains(got[0].Body, "@"+h) {
		t.Errorf("a train that exited before it was seen running: %+v; want one event", got)
	}
}

func TestWatchTrainsDoesntRepeatAfterTheDaemonStartsAgain(t *testing.T) {
	w := trainWatchFixture(t)
	h := w.start("Check 500s")
	w.exit(h)
	w.step(time.Second)
	if got := w.step(time.Second); len(got) != 0 {
		t.Fatalf("exited on: %+v; want it told once", got)
	}
	w.f.svc.trainEpisodes, w.f.svc.trainsWatched = nil, time.Time{}
	if got := w.step(time.Minute); len(got) != 0 {
		t.Errorf("after the daemon started again: %+v; want the exit told once", got)
	}
}

func TestWatchTrainsLeavesFinishedAndEndedTrainsAlone(t *testing.T) {
	ctx := context.Background()
	w := trainWatchFixture(t)
	reported, ended, ending := w.start("Reports"), w.start("Ended"), w.start("Ended too")
	if _, err := w.f.svc.TrainRelaySend(ctx, "r", reported, "track", relay.Report, "Root cause.", relay.Fields{Outcome: relay.Done}); err != nil {
		t.Fatal(err)
	}
	w.panes.screen = trustScreen
	w.step(0)
	if _, err := w.f.svc.EndTrain(ctx, "r", ended); err != nil {
		t.Fatal(err)
	}
	w.panes.screen = ""
	w.exit(reported)
	w.exit(ending)
	got := w.step(time.Second)
	if len(got) != 1 || !strings.HasPrefix(got[0].Body, "@"+ending+",") {
		t.Fatalf("one train reported and exited, one was ended, one exited: %+v; want one event, for the last", got)
	}
	if _, err := w.f.svc.EndTrain(ctx, "r", ending); err != nil {
		t.Fatal(err)
	}
	if got := w.step(time.Hour); len(got) != 0 {
		t.Errorf("after they were ended: %+v; want no event", got)
	}
	if n := len(w.f.svc.trainEpisodes); n != 1 {
		t.Errorf("%d episodes kept; want the reported train's alone", n)
	}
}

// A reviewer on a prompt, or that exited without a report, wakes its
// track as a plugin train does; one that reported and exited doesn't.
func TestWatchTrainsTellsOfTheReviewer(t *testing.T) {
	w := trainWatchFixture(t)
	h := reviewOn(t, w.f, w.api).Handle
	w.panes.screen = trustScreen
	if got := w.step(0); len(got) != 0 {
		t.Fatalf("a reviewer on a prompt: %+v; want no event yet", got)
	}
	got := w.step(episode.Wait)
	if len(got) != 1 || got[0].Outcome != relay.NeedsInput || !strings.Contains(got[0].Body, "@"+h) || !strings.Contains(got[0].Body, "tell the user") {
		t.Fatalf("a reviewer waiting a minute: %+v; want one needs-input event", got)
	}
	if got := w.step(time.Hour); len(got) != 0 {
		t.Errorf("waiting on: %+v; want no second event", got)
	}
	w.panes.screen = ""
	w.exit(h)
	got = w.step(time.Second)
	if len(got) != 1 || !strings.Contains(got[0].Body, "tracks train end "+h) || !strings.Contains(got[0].Body, "tracks review") {
		t.Fatalf("a reviewer that exited: %+v; want one event with how to end it and review again", got)
	}
	if got := w.step(time.Hour); len(got) != 0 {
		t.Errorf("exited on: %+v; want no second event", got)
	}

	done := reviewOn(t, w.f, w.api).Handle
	if err := os.WriteFile(filepath.Join(w.f.svc.trainDir("r", done), "report.md"), []byte("Fine.\n\nREVIEW OUTCOME: pass\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.exit(done)
	if got := w.step(time.Hour); len(got) != 0 {
		t.Errorf("a reviewer that reported and exited: %+v; want no event", got)
	}
}

// A train started and exited within the millisecond Tracks first looked
// is still told: its record keeps milliseconds only.
func TestWatchTrainsTellsOfAFailureInTheFirstMillisecond(t *testing.T) {
	w := trainWatchFixture(t)
	w.now = w.now.Add(500 * time.Microsecond)
	h := w.start("Check 500s")
	w.exit(h)
	if got := w.step(0); len(got) != 1 || !strings.Contains(got[0].Body, "@"+h) {
		t.Errorf("a train that exited as Tracks first looked: %+v; want one event", got)
	}
}

// Without its records a train's start isn't known: nothing is decided
// until the next tick, which reads them.
func TestWatchTrainsWaitsForTheRecords(t *testing.T) {
	w := trainWatchFixture(t)
	tr := train.Train{Handle: "investigate-1", Agent: "datadog/investigate", Status: track.Exited}
	runs := []reviewerRunState{{handle: tr.Handle, run: "run-1"}}
	seen := map[string]bool{}
	if err := w.f.svc.watchTrains(context.Background(), track.Track{ID: "r"}, []train.Train{tr}, runs, nil, seen); err != nil {
		t.Fatal(err)
	}
	if !seen["run-1"] || len(w.f.svc.trainEpisodes) != 0 {
		t.Errorf("seen %v, episodes %v; want the run kept, no episode started", seen, w.f.svc.trainEpisodes)
	}
	if got := w.events(); len(got) != 0 {
		t.Errorf("without records: %+v; want no event", got)
	}
}

// Tracks looking at no track at all still counts as looking: a train
// that started and exited after is told.
func TestWatchTrainsTellsOfAFailureAfterAnEmptyPass(t *testing.T) {
	w := trainWatchFixture(t)
	windows := w.f.windows.windows
	w.f.windows.windows = nil
	w.step(0)
	w.now = w.now.Add(time.Second)
	h := w.start("Check 500s")
	w.exit(h)
	w.f.windows.windows = windows
	if got := w.step(time.Second); len(got) != 1 || !strings.Contains(got[0].Body, "@"+h) {
		t.Errorf("a train that exited between two passes: %+v; want one event", got)
	}
}

// A reviewer already exited when the daemon starts again isn't told twice.
func TestWatchTrainsDoesntRepeatTheReviewerAfterTheDaemonStartsAgain(t *testing.T) {
	w := trainWatchFixture(t)
	w.step(0)
	h := reviewOn(t, w.f, w.api).Handle
	w.exit(h)
	if got := w.step(time.Second); len(got) != 1 {
		t.Fatalf("a reviewer that exited: %+v; want one event", got)
	}
	w.f.svc.trainEpisodes, w.f.svc.trainsWatched = nil, time.Time{}
	if got := w.step(time.Minute); len(got) != 0 {
		t.Errorf("after the daemon started again: %+v; want the exit told once", got)
	}
}
