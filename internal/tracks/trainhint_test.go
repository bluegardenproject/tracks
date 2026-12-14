package tracks

import (
	"context"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/plugin"
	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/train"
)

const logsManifestYAML = `protocol: 1.3
name: logs
display_name: Logs
engines: [claude]
components:
  - kind: train
    name: investigate
    lifecycle: one-shot
    permissions: read
    brief: briefs/investigate.md
    requires_mcp: [datadog]
    relay:
      sends: [report]
`

func TestStartableTrainsLeavesOutTheReviewer(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	if kinds, err := f.svc.StartableTrains(ctx); err != nil || len(kinds) != 0 {
		t.Fatalf("no plugins: %+v, %v; want none", kinds, err)
	}
	installTestPlugin(t, f, logsManifestYAML, "Brief.", true)
	kinds, err := f.svc.StartableTrains(ctx)
	if err != nil || len(kinds) != 1 || kinds[0].Name != "logs/investigate" || kinds[0].Display != "Logs" {
		t.Fatalf("StartableTrains = %+v, %v; want logs/investigate alone", kinds, err)
	}
	if err := f.store.SetPluginEnabled(ctx, "logs", false); err != nil {
		t.Fatal(err)
	}
	if kinds, err := f.svc.StartableTrains(ctx); err != nil || len(kinds) != 0 {
		t.Errorf("a disabled plugin's train is startable: %+v, %v", kinds, err)
	}
}

func TestTrainCovering(t *testing.T) {
	kinds := []train.Kind{
		train.BuiltInReviewer(),
		{Name: "logs/investigate", RequiresMCP: reqs("datadog")},
		{Name: "funnels/report", RequiresMCP: reqs("Mixpanel", "claude.ai Mixpanel EU")},
	}
	for _, tc := range []struct {
		tool, kind, server string
	}{
		{"mcp__claude_ai_Datadog__search_datadog_logs", "logs/investigate", "datadog"},
		{"mcp__datadog__query", "logs/investigate", "datadog"},
		{"mcp__claude_ai_Mixpanel__Run-Query", "funnels/report", "Mixpanel"},
		{"mcp__claude_ai_Mixpanel_EU__Run-Query", "funnels/report", "claude.ai Mixpanel EU"},
		{"mcp__claude_ai_Mixpanel_EU_Extra__Run-Query", "", ""},
		{"mcp__claude_ai_Slack__slack_send_message", "", ""},
		{"mcp__tracks__relay_send", "", ""},
		{"Bash", "", ""},
		{"", "", ""},
	} {
		k, server, ok := trainCovering(tc.tool, kinds)
		if ok != (tc.kind != "") || k.Name != tc.kind || server != tc.server {
			t.Errorf("trainCovering(%q) = %q, %q, %v; want %q, %q", tc.tool, k.Name, server, ok, tc.kind, tc.server)
		}
	}
	// Tracks' own server is never covered, even by a plugin that names it.
	own := []train.Kind{{Name: "x/y", RequiresMCP: reqs("tracks")}}
	if _, _, ok := trainCovering("mcp__tracks__train_start", own); ok {
		t.Error("a train covers Tracks' own MCP server")
	}
}

func TestTrainHintOncePerServerAndAgent(t *testing.T) {
	ctx := context.Background()
	f, _, _, _ := twoTargets(t, "claude")
	dir := installTestPlugin(t, f, logsManifestYAML, "Brief.", true)
	const logs = "mcp__claude_ai_Datadog__search_datadog_logs"
	const want = "The logs/investigate train covers datadog: start it with train_start to keep the raw data out of your context."

	got, err := f.svc.TrainHint(ctx, "r", logs, "s1", "")
	if err != nil || got != want {
		t.Fatalf("first call = %q, %v; want %q", got, err, want)
	}
	for _, other := range []string{logs, "mcp__claude_ai_Datadog__get_datadog_metric"} {
		if got, err := f.svc.TrainHint(ctx, "r", other, "s1", ""); err != nil || got != "" {
			t.Errorf("%s again = %q, %v; want no repeat", other, got, err)
		}
	}
	if got, _ := f.svc.TrainHint(ctx, "r", logs, "s2", ""); got != want {
		t.Errorf("a new session was told %q; want the hint", got)
	}
	if got, _ := f.svc.TrainHint(ctx, "r", logs, "s1", "sub-1"); got != want {
		t.Errorf("a subagent was told %q; want the hint", got)
	}
	for _, tool := range []string{"mcp__claude_ai_Slack__slack_send_message", "mcp__tracks__train_start", "Bash"} {
		if got, err := f.svc.TrainHint(ctx, "r", tool, "s3", ""); err != nil || got != "" {
			t.Errorf("%s: hint %q, %v; want none", tool, got, err)
		}
	}

	// Plugins are read on each call: a removed one stops hinting, and
	// forgetting a track's hints lets a server be hinted again.
	if err := f.store.SetPluginEnabled(ctx, "logs", false); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.svc.TrainHint(ctx, "r", logs, "s4", ""); got != "" {
		t.Errorf("a disabled plugin's train hinted: %q", got)
	}
	if err := f.store.SetPluginEnabled(ctx, "logs", true); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.svc.TrainHint(ctx, "r", logs, "s4", ""); got != want {
		t.Errorf("re-enabled: %q; want the hint", got)
	}
	f.svc.hints.forget("r")
	if got, _ := f.svc.TrainHint(ctx, "r", logs, "s1", ""); got != want {
		t.Errorf("after forgetting: %q; want the hint", got)
	}
	_ = dir
}

func TestTrainHintOnlyForAnOpenClaudeTrack(t *testing.T) {
	ctx := context.Background()
	f, _, _, _ := twoTargets(t, "claude")
	installTestPlugin(t, f, logsManifestYAML, "Brief.", true)
	const logs = "mcp__claude_ai_Datadog__search_datadog_logs"
	if got, err := f.svc.TrainHint(ctx, "gone", logs, "s", ""); err != nil || got != "" {
		t.Errorf("an unknown track: %q, %v; want none", got, err)
	}
	if err := f.store.AddTrack(ctx, track.Track{ID: "c", Kind: track.Work, Name: "c", Engine: "cursor"}); err != nil {
		t.Fatal(err)
	}
	if got, err := f.svc.TrainHint(ctx, "c", logs, "s", ""); err != nil || got != "" {
		t.Errorf("a Cursor track: %q, %v; want none", got, err)
	}
}

func TestSideTrackStartsTrainsAndHearsTheirReports(t *testing.T) {
	ctx := context.Background()
	f, main, st := sideFixture(t)
	f.svc.Reviewers = &fakeReviewers{}
	installTestPlugin(t, f, logsManifestYAML, "Brief.", true)
	f.svc.ListMCP = func(context.Context, string) ([]agents.MCPServer, error) {
		return []agents.MCPServer{{Name: "claude.ai Datadog", Status: "✔ Connected", State: agents.MCPReady}}, nil
	}
	const logs = "mcp__claude_ai_Datadog__search_datadog_logs"
	if got, err := f.svc.TrainHint(ctx, st.ID, logs, "s", ""); err != nil || !strings.Contains(got, "logs/investigate") {
		t.Errorf("a side track's hint = %q, %v; want the train named", got, err)
	}
	started, err := f.svc.StartTrain(ctx, TrainStartRequest{ID: st.ID, Kind: "logs/investigate", Task: "Count the 500s."})
	if err != nil {
		t.Fatalf("a side track starts a train: %v", err)
	}
	if _, err := f.svc.TrainRelaySend(ctx, st.ID, started.Handle, "track", relay.Report, "None in the last hour.", relay.Fields{Outcome: relay.Done}); err != nil {
		t.Fatal(err)
	}
	msgs, err := f.svc.RelayRead(ctx, st.ID, relay.TrackHandle)
	var report *relay.Message
	for i := range msgs {
		if msgs[i].From == started.Handle {
			report = &msgs[i]
		}
	}
	if err != nil || report == nil || report.To != relay.TrackHandle || report.Body != "None in the last hour." {
		t.Fatalf("the side track read %+v, %v; want the train's report", msgs, err)
	}
	mainMsgs, err := f.store.RelayUnread(ctx, main.ID, relay.TrackHandle)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range mainMsgs {
		if m.From == started.Handle {
			t.Errorf("the train's report went to the main track's relay: %+v", m)
		}
	}
	trains, err := f.svc.Trains(ctx, st.ID)
	if err != nil || len(trains) != 1 || trains[0].Handle != started.Handle {
		t.Errorf("the side track's trains = %+v, %v", trains, err)
	}
}

func reqs(servers ...string) []plugin.MCPRequirement {
	var out []plugin.MCPRequirement
	for _, s := range servers {
		out = append(out, plugin.MCPRequirement{Server: s})
	}
	return out
}
