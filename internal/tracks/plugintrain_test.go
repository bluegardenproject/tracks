package tracks

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/golden"
	"github.com/bluegardenproject/tracks/internal/hooks"
	"github.com/bluegardenproject/tracks/internal/plugin"
	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/trackwin"
	"github.com/bluegardenproject/tracks/internal/train"
)

const datadogManifestYAML = `protocol: 1
name: datadog
engines: [claude]
settings:
  - { name: env, type: string, default: "" }
  - { name: window, type: string, default: "1h" }
components:
  - kind: train
    name: investigate
    lifecycle: one-shot
    permissions: read
    brief: briefs/investigate.md
    requires_mcp: [datadog]
    defaults: { engine: claude, model: sonnet }
    relay:
      sends: [report, question]
      reads: true
`

func installTestPlugin(t *testing.T, f *fixture, yamlText, briefText string, enabled bool) string {
	t.Helper()
	dir := t.TempDir()
	storeTestPlugin(t, f, dir, dir, true, yamlText, briefText, enabled)
	return dir
}

// storeTestPlugin writes a plugin into dir and records it as installed
// with storeDir as its folder: dir itself, or a link to it.
func storeTestPlugin(t *testing.T, f *fixture, dir, storeDir string, local bool, yamlText, briefText string, enabled bool) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "briefs"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, plugin.File), []byte(yamlText), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "briefs", "investigate.md"), []byte(briefText), 0o600); err != nil {
		t.Fatal(err)
	}
	m, _, err := plugin.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	approved, err := json.Marshal(plugin.ApprovalOf(m))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.AddPlugin(context.Background(), store.Plugin{
		Name:     m.Name,
		Source:   dir,
		Local:    local,
		Dir:      storeDir,
		Enabled:  enabled,
		Approved: string(approved),
	}); err != nil {
		t.Fatal(err)
	}
}

func TestTrainKindsRegistry(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	dir := installTestPlugin(t, f, datadogManifestYAML, "Investigate logs.", true)

	reg, err := f.svc.TrainKinds(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reg.Lookup("reviewer"); !ok {
		t.Error("registry missing built-in reviewer")
	}
	k, ok := reg.Lookup("datadog/investigate")
	if !ok || k.DefaultModel != "sonnet" || !k.ReadsRelay() {
		t.Fatalf("registry lookup datadog/investigate = %+v, %v", k, ok)
	}

	// Disabling hides it from the registry.
	if err := f.store.SetPluginEnabled(ctx, "datadog", false); err != nil {
		t.Fatal(err)
	}
	reg, err = f.svc.TrainKinds(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reg.Lookup("datadog/investigate"); ok {
		t.Error("disabled plugin should not be in registry")
	}

	// Re-enabling and widening permissions without update hides it from registry.
	if err := f.store.SetPluginEnabled(ctx, "datadog", true); err != nil {
		t.Fatal(err)
	}
	widened := strings.Replace(datadogManifestYAML, "requires_mcp: [datadog]", "requires_mcp: [datadog, slack]", 1)
	if err := os.WriteFile(filepath.Join(dir, plugin.File), []byte(widened), 0o600); err != nil {
		t.Fatal(err)
	}
	reg, err = f.svc.TrainKinds(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reg.Lookup("datadog/investigate"); ok {
		t.Error("unapproved manifest change should not be in registry")
	}
}

func TestStartPluginTrainLimitsConnectorTools(t *testing.T) {
	ctx := context.Background()
	f, panes, _, _ := twoTargets(t, "claude")
	manifest := strings.Replace(datadogManifestYAML, "protocol: 1\n", "protocol: 1.4\n", 1)
	manifest = strings.Replace(manifest, "    requires_mcp: [datadog]\n", `    requires_mcp:
      - Mixpanel
      - server: Mixpanel EU MCP (For Agent Intent & Platform)
        tools: [Run-Query, Get-Events]
`, 1)
	installTestPlugin(t, f, manifest, "Brief.", true)
	f.svc.ListMCP = func(context.Context, string) ([]agents.MCPServer, error) {
		return []agents.MCPServer{
			{Name: "claude.ai Mixpanel", Status: "✔ Connected", State: agents.MCPReady},
			{Name: "claude.ai Mixpanel EU MCP (For Agent Intent &  Platform)", Status: "✔ Connected", State: agents.MCPReady},
			{Name: "claude.ai Slack", Status: "✔ Connected", State: agents.MCPReady},
		}, nil
	}
	started, err := f.svc.StartTrain(ctx, TrainStartRequest{ID: "r", Kind: "datadog/investigate", Task: "Check funnels"})
	if err != nil {
		t.Fatalf("StartTrain: %v", err)
	}
	const eu = "mcp__claude_ai_Mixpanel_EU_MCP_For_Agent_Intent_Platform"
	hooksDir := filepath.Join(f.svc.trainDir("r", started.Handle), "hooks")
	gate, err := hooks.LoadMCPGate(filepath.Join(hooksDir, "mcp-gate.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(gate.Allow, []string{"mcp__claude_ai_Mixpanel", eu}) || len(gate.Limits) != 1 || !slices.Equal(gate.Limits[eu], []string{"Run-Query", "Get-Events"}) {
		t.Errorf("gate = %+v, want both Mixpanel connectors, the EU one limited to two tools", gate)
	}
	settings, err := os.ReadFile(filepath.Join(hooksDir, "claude-settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"mcp__claude_ai_Mixpanel"`, `"` + eu + `__Run-Query"`, `"` + eu + `__Get-Events"`} {
		if !strings.Contains(string(settings), want) {
			t.Errorf("settings lack %s:\n%s", want, settings)
		}
	}
	if strings.Contains(string(settings), `"`+eu+`"`) {
		t.Errorf("settings allow the whole limited server:\n%s", settings)
	}
	cmd := panes.specs[0].Process.Command
	if !strings.Contains(cmd, "mcp__claude_ai_Slack") || strings.Contains(cmd, "mcp__claude_ai_Mixpanel") {
		t.Errorf("only Slack should be disallowed:\n%s", cmd)
	}
}

func TestStartPluginTrainAndLifecycle(t *testing.T) {
	ctx := context.Background()
	f, panes, api, _ := twoTargets(t, "claude")
	dir := installTestPlugin(t, f, datadogManifestYAML, "Initial brief.", true)
	f.svc.ListMCP = func(context.Context, string) ([]agents.MCPServer, error) {
		return []agents.MCPServer{
			{Name: "figma", Status: "✔ Connected", State: agents.MCPReady},
			{Name: "claude.ai Datadog", Status: "✔ Connected", State: agents.MCPReady},
			{Name: "claude.ai Slack", Status: "✔ Connected", State: agents.MCPReady},
		}, nil
	}

	// Start two instances concurrently on the same track.
	first, err := f.svc.StartTrain(ctx, TrainStartRequest{ID: "r", Kind: "datadog/investigate", Task: "Check 500s on checkout"})
	if err != nil {
		t.Fatalf("StartTrain 1: %v", err)
	}
	second, err := f.svc.StartTrain(ctx, TrainStartRequest{ID: "r", Kind: "datadog/investigate", Task: "Check latency on auth"})
	if err != nil {
		t.Fatalf("StartTrain 2: %v", err)
	}
	if first.Handle == second.Handle || !strings.HasPrefix(first.Handle, "investigate-") || !strings.HasPrefix(second.Handle, "investigate-") {
		t.Errorf("handles = %q, %q; want two distinct investigate-* handles", first.Handle, second.Handle)
	}
	if first.Engine != "Claude Code (sonnet)" {
		t.Errorf("engine = %q, want Claude Code (sonnet)", first.Engine)
	}
	if len(panes.specs) != 2 {
		t.Fatalf("opened %d panes, want 2", len(panes.specs))
	}
	spec := panes.specs[0]
	if spec.Role != trackwin.RoleTrain || spec.Dir != api {
		t.Errorf("spec role=%q dir=%q; want %q, %q", spec.Role, spec.Dir, trackwin.RoleTrain, api)
	}
	// Verify command line and settings.
	for _, want := range []string{
		"TRACKS_TRAIN=",
		agents.TokenEnv + "=",
		"--permission-mode",
		"default",
		"--tools",
		"Read,Grep,Glob,ToolSearch",
		"mcp__claude_ai_Slack",
		"mcp__figma",
		"--mcp-config",
		"--append-system-prompt-file",
		filepath.Join("briefs", "investigate.md"),
	} {
		if !strings.Contains(spec.Process.Command, want) {
			t.Errorf("command missing %q:\n%s", want, spec.Process.Command)
		}
	}
	if strings.Contains(spec.Process.Command, "--strict-mcp-config") {
		t.Errorf("command must not use --strict-mcp-config")
	}
	prompt := trainPrompt(t, f, first.Handle)
	for _, want := range []string{"Check 500s on checkout", "window: 1h"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt missing %q:\n%s", want, prompt)
		}
	}
	if strings.Contains(spec.Process.Command, "Check 500s on checkout") || !strings.Contains(spec.Process.Command, filepath.Join(f.svc.trainDir("r", first.Handle), "prompt.md")) {
		t.Errorf("the command should read the prompt from its file, not hold it:\n%s", spec.Process.Command)
	}
	// Settings file allows mcp__tracks and mcp__claude_ai_Datadog.
	settingsBytes, err := os.ReadFile(filepath.Join(f.svc.trainDir("r", first.Handle), "hooks", "claude-settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(settingsBytes), `"mcp__tracks"`) || !strings.Contains(string(settingsBytes), `"mcp__claude_ai_Datadog"`) {
		t.Errorf("settings.json missing allow entries:\n%s", settingsBytes)
	}
	// The MCP allowlist: a PreToolUse gate on mcp__ tools, and its file.
	hooksDir := filepath.Join(f.svc.trainDir("r", first.Handle), "hooks")
	if !strings.Contains(string(settingsBytes), `"matcher": "mcp__.*"`) || !strings.Contains(string(settingsBytes), "hook --mcp-gate") {
		t.Errorf("settings.json missing the MCP gate hook:\n%s", settingsBytes)
	}
	if !strings.Contains(string(settingsBytes), `"SessionStart"`) || !strings.Contains(string(settingsBytes), "hook --mcp-wait 5") {
		t.Errorf("settings.json missing the connector wait:\n%s", settingsBytes)
	}
	gate, err := hooks.LoadMCPGate(filepath.Join(hooksDir, "mcp-gate.json"))
	if err != nil || len(gate.Allow) != 1 || gate.Allow[0] != "mcp__claude_ai_Datadog" || len(gate.Requires) != 1 || gate.Requires[0] != "datadog" {
		t.Errorf("mcp-gate.json = %+v, %v; want Datadog allowed, requires datadog", gate, err)
	}

	// Both appear in Trains() as active.
	listed, err := f.svc.Trains(ctx, "r")
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 2 {
		t.Fatalf("Trains() = %d, want 2", len(listed))
	}
	for _, tr := range listed {
		if tr.Agent != train.Agent("datadog/investigate") || tr.Status != track.Active || !tr.ReadsRelay {
			t.Errorf("unexpected train entry: %+v", tr)
		}
	}

	// Train sends a report on the relay -> status becomes done with outcome badge.
	if _, err := f.svc.TrainRelaySend(ctx, "r", first.Handle, "track", relay.Event, "not allowed", relay.Fields{}); err == nil {
		t.Error("sending disallowed kind 'event' should fail")
	}
	msg, err := f.svc.TrainRelaySend(ctx, "r", first.Handle, "track", relay.Report, "Root cause: null pointer.", relay.Fields{Outcome: relay.Done})
	if err != nil {
		t.Fatalf("TrainRelaySend report: %v", err)
	}
	if msg.From != first.Handle || msg.To != relay.TrackHandle {
		t.Errorf("report message = %+v", msg)
	}
	listed, err = f.svc.Trains(ctx, "r")
	if err != nil {
		t.Fatal(err)
	}
	for _, tr := range listed {
		if tr.Handle == first.Handle && (tr.Status != track.Done || tr.Outcome != track.Done) {
			t.Errorf("after report, train = %+v; want done/done", tr)
		}
		if tr.Handle == second.Handle && tr.Status != track.Active {
			t.Errorf("second train = %+v; want still active", tr)
		}
	}

	// Track can send a question to a train with reads: true, and the train can read it.
	if _, err := f.svc.RelaySend(ctx, "r", second.Handle, relay.Question, "Any trace IDs?", relay.Fields{}); err != nil {
		t.Fatalf("track RelaySend to plugin train: %v", err)
	}
	msgs, err := f.svc.TrainRelayRead(ctx, "r", second.Handle)
	if err != nil || len(msgs) == 0 {
		t.Fatalf("TrainRelayRead = %+v, %v", msgs, err)
	}

	// Live editing: modifying brief works without approval; modifying requires_mcp refuses.
	if err := os.WriteFile(filepath.Join(dir, "briefs", "investigate.md"), []byte("Updated brief."), 0o600); err != nil {
		t.Fatal(err)
	}
	third, err := f.svc.StartTrain(ctx, TrainStartRequest{ID: "r", Kind: "datadog/investigate", Task: "Check again"})
	if err != nil {
		t.Fatalf("StartTrain after brief edit: %v", err)
	}
	widened := strings.Replace(datadogManifestYAML, "requires_mcp: [datadog]", "requires_mcp: [datadog, slack]", 1)
	if err := os.WriteFile(filepath.Join(dir, plugin.File), []byte(widened), 0o600); err != nil {
		t.Fatal(err)
	}
	var p Problem
	if _, err := f.svc.StartTrain(ctx, TrainStartRequest{ID: "r", Kind: "datadog/investigate", Task: "Should fail"}); !errors.As(err, &p) || !strings.Contains(err.Error(), "tracks plugin update datadog") {
		t.Errorf("StartTrain after manifest permission change = %v; want tracks plugin update datadog", err)
	}

	// Ending a train closes it and drops it from Trains().
	if _, err := f.svc.EndTrain(ctx, "r", third.Handle); err != nil {
		t.Fatalf("EndTrain: %v", err)
	}
	listed, err = f.svc.Trains(ctx, "r")
	if err != nil || len(listed) != 2 {
		t.Errorf("after EndTrain, Trains() = %d, %v; want 2", len(listed), err)
	}
}

func TestStartPluginTrainRefusals(t *testing.T) {
	ctx := context.Background()
	f, _, _, _ := twoTargets(t, "claude")
	installTestPlugin(t, f, datadogManifestYAML, "Brief.", true)

	// Missing required MCP server.
	f.svc.ListMCP = func(context.Context, string) ([]agents.MCPServer, error) {
		return []agents.MCPServer{{Name: "figma", Status: "✔ Connected", State: agents.MCPReady}}, nil
	}
	if _, err := f.svc.StartTrain(ctx, TrainStartRequest{ID: "r", Kind: "datadog/investigate", Task: "x"}); err == nil || !strings.Contains(err.Error(), "datadog") {
		t.Errorf("missing MCP err = %v, want error naming datadog", err)
	}

	// Unauthenticated required MCP server.
	f.svc.ListMCP = func(context.Context, string) ([]agents.MCPServer, error) {
		return []agents.MCPServer{{Name: "claude.ai Datadog", Status: "! Needs authentication", State: agents.MCPAttention}}, nil
	}
	if _, err := f.svc.StartTrain(ctx, TrainStartRequest{ID: "r", Kind: "datadog/investigate", Task: "x"}); err == nil || !strings.Contains(err.Error(), "Needs authentication") {
		t.Errorf("unauth MCP err = %v, want Needs authentication", err)
	}

	// Non-Claude engine refused.
	cursorYAML := strings.Replace(datadogManifestYAML, "engines: [claude]", "engines: [cursor]", 1)
	cursorYAML = strings.Replace(cursorYAML, "name: datadog", "name: datadog-cursor", 1)
	cursorYAML = strings.Replace(cursorYAML, "engine: claude", "engine: cursor", 1)
	installTestPlugin(t, f, cursorYAML, "Brief.", true)
	if _, err := f.svc.StartTrain(ctx, TrainStartRequest{ID: "r", Kind: "datadog-cursor/investigate", Task: "x"}); err == nil || !strings.Contains(err.Error(), "Claude Code only") {
		t.Errorf("cursor engine err = %v, want Claude Code only", err)
	}
}

func TestStartPluginTrainAllowsReadingItsFolder(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	realBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(base, "src")
	link := filepath.Join(base, "link")
	spaced := filepath.Join(base, "my plugin (v2)")
	for _, d := range []string{linked, spaced} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(linked, link); err != nil {
		t.Fatal(err)
	}
	pinned := filepath.Join(base, "clone")
	subfolder := filepath.Join(pinned, "plugins", "datadog")
	rule := func(dir string) string { return "Read(/" + dir + "/**)" }
	cases := []struct {
		name, dir, store, want string
		local                  bool
	}{
		{"linked", linked, link, filepath.Join(realBase, "src"), true},
		{"pinned", pinned, pinned, filepath.Join(realBase, "clone"), false},
		{"pinned subfolder", subfolder, subfolder, filepath.Join(realBase, "clone", "plugins", "datadog"), false},
		{"spaces and parentheses", spaced, spaced, filepath.Join(realBase, "my plugin (v2)"), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, panes, _, _ := twoTargets(t, "claude")
			storeTestPlugin(t, f, c.dir, c.store, c.local, datadogManifestYAML, "Brief.", true)
			f.svc.ListMCP = func(context.Context, string) ([]agents.MCPServer, error) {
				return []agents.MCPServer{{Name: "claude.ai Datadog", Status: "✔ Connected", State: agents.MCPReady}}, nil
			}
			started, err := f.svc.StartTrain(ctx, TrainStartRequest{ID: "r", Kind: "datadog/investigate", Task: "Check 500s"})
			if err != nil {
				t.Fatalf("StartTrain: %v", err)
			}
			if cmd := panes.specs[0].Process.Command; strings.Contains(cmd, "--add-dir") {
				t.Errorf("command has --add-dir, which makes Claude Code ask to trust the folder:\n%s", cmd)
			}
			b, err := os.ReadFile(filepath.Join(f.svc.trainDir("r", started.Handle), "hooks", "claude-settings.json"))
			if err != nil {
				t.Fatal(err)
			}
			var st struct {
				Permissions struct {
					Allow []string `json:"allow"`
				} `json:"permissions"`
			}
			if err := json.Unmarshal(b, &st); err != nil {
				t.Fatal(err)
			}
			var reads []string
			for _, a := range st.Permissions.Allow {
				if strings.HasPrefix(a, "Read(") {
					reads = append(reads, a)
				}
				if strings.HasPrefix(a, "Edit") || strings.HasPrefix(a, "Write") {
					t.Errorf("allow has %q: a train only reads its folder", a)
				}
			}
			wantRules := []string{rule(c.want)}
			if c.store != c.want {
				wantRules = append(wantRules, rule(c.store))
			}
			if !slices.Equal(reads, wantRules) {
				t.Errorf("read rules = %q, want %q", reads, wantRules)
			}
			if want := "Your plugin's files are in " + c.want + "; your brief says which to read."; !strings.Contains(trainPrompt(t, f, started.Handle), want) {
				t.Errorf("prompt missing %q", want)
			}
		})
	}
}

func TestStartPluginTrainRefusesAFolderRulesCantMatch(t *testing.T) {
	f, panes, _, _ := twoTargets(t, "claude")
	dir := filepath.Join(t.TempDir(), "plugin[1]")
	storeTestPlugin(t, f, dir, dir, true, datadogManifestYAML, "Brief.", true)
	f.svc.ListMCP = func(context.Context, string) ([]agents.MCPServer, error) {
		return []agents.MCPServer{{Name: "claude.ai Datadog", Status: "✔ Connected", State: agents.MCPReady}}, nil
	}
	_, err := f.svc.StartTrain(context.Background(), TrainStartRequest{ID: "r", Kind: "datadog/investigate", Task: "x"})
	if err == nil || !strings.Contains(err.Error(), "can't match literally") {
		t.Errorf("err = %v, want the folder refused", err)
	}
	if len(panes.specs) != 0 {
		t.Errorf("a train started: %v", panes.specs)
	}
}

func TestPluginTrainPromptGolden(t *testing.T) {
	settings := []plugin.Setting{{Name: "env", Type: "string", Default: "dev"}, {Name: "limit", Type: "int", Default: 10}}
	golden.Check(t, filepath.Join("testdata", "plugin-train-prompt.golden"),
		pluginTrainPrompt("Check 500s on checkout", "/plugins/datadog", settings, map[string]any{"env": "prod"})+"\n")
}

func TestPluginTrainPromptSettings(t *testing.T) {
	schema := []plugin.Setting{
		{Name: "env", Type: "string", Default: "dev"},
		{Name: "mode", Type: "string", Values: []string{"fast", "deep"}, Default: "fast"},
		{Name: "strict", Type: "bool", Default: true},
		{Name: "limit", Type: "int", Default: 10},
	}

	t.Run("defaults when stored is nil", func(t *testing.T) {
		got := pluginTrainPrompt("Check logs", "/plugins/datadog", schema, nil)
		wantBlock := "\n\nPlugin settings (data):\nenv: dev\nmode: fast\nstrict: true\nlimit: 10\n"
		if !strings.Contains(got, wantBlock) {
			t.Errorf("prompt = %q, want block %q", got, wantBlock)
		}
	})

	t.Run("stored wins over default, unknown keys omitted", func(t *testing.T) {
		got := pluginTrainPrompt("Check logs", "/plugins/datadog", schema, map[string]any{
			"env":     "prod",
			"mode":    "deep",
			"strict":  false,
			"limit":   float64(25),
			"removed": "stale",
		})
		wantBlock := "\n\nPlugin settings (data):\nenv: prod\nmode: deep\nstrict: false\nlimit: 25\n"
		if !strings.Contains(got, wantBlock) {
			t.Errorf("prompt = %q, want block %q", got, wantBlock)
		}
		if strings.Contains(got, "removed") || strings.Contains(got, "stale") {
			t.Errorf("prompt kept setting not in manifest:\n%s", got)
		}
	})

	t.Run("wrong types fall back to default", func(t *testing.T) {
		got := pluginTrainPrompt("Check logs", "/plugins/datadog", schema, map[string]any{
			"env":    123,
			"mode":   "invalid",
			"strict": "false",
			"limit":  1.5,
		})
		wantBlock := "\n\nPlugin settings (data):\nenv: dev\nmode: fast\nstrict: true\nlimit: 10\n"
		if !strings.Contains(got, wantBlock) {
			t.Errorf("prompt = %q, want block %q", got, wantBlock)
		}
	})

	t.Run("no manifest settings omits block", func(t *testing.T) {
		got := pluginTrainPrompt("Check logs", "/plugins/datadog", nil, map[string]any{"removed": "stale"})
		if strings.Contains(got, "Plugin settings") || strings.Contains(got, "removed") {
			t.Errorf("prompt unexpectedly included settings block:\n%s", got)
		}
	})
}

func TestStartPluginTrainUsesStoredSettingsLive(t *testing.T) {
	ctx := context.Background()
	f, _, _, _ := twoTargets(t, "claude")
	installTestPlugin(t, f, datadogManifestYAML, "Brief.", true)
	f.svc.ListMCP = func(context.Context, string) ([]agents.MCPServer, error) {
		return []agents.MCPServer{
			{Name: "claude.ai Datadog", Status: "✔ Connected", State: agents.MCPReady},
		}, nil
	}

	if err := f.store.SetPluginSettings(ctx, "datadog", `{"env":"prod","removed":"old"}`); err != nil {
		t.Fatal(err)
	}
	first, err := f.svc.StartTrain(ctx, TrainStartRequest{ID: "r", Kind: "datadog/investigate", Task: "First run"})
	if err != nil {
		t.Fatalf("StartTrain 1: %v", err)
	}
	cmd1 := trainPrompt(t, f, first.Handle)
	if !strings.Contains(cmd1, "env: prod") || !strings.Contains(cmd1, "window: 1h") {
		t.Errorf("first command missing expected settings:\n%s", cmd1)
	}
	if strings.Contains(cmd1, "removed") {
		t.Errorf("first command included removed setting:\n%s", cmd1)
	}

	// Changing settings in the store applies to the next train without restart.
	if err := f.store.SetPluginSettings(ctx, "datadog", `{"env":"staging","window":"24h"}`); err != nil {
		t.Fatal(err)
	}
	second, err := f.svc.StartTrain(ctx, TrainStartRequest{ID: "r", Kind: "datadog/investigate", Task: "Second run"})
	if err != nil {
		t.Fatalf("StartTrain 2: %v", err)
	}
	cmd2 := trainPrompt(t, f, second.Handle)
	if !strings.Contains(cmd2, "env: staging") || !strings.Contains(cmd2, "window: 24h") {
		t.Errorf("second command did not pick up updated settings:\n%s", cmd2)
	}
}

// trainPrompt is the first prompt of train handle on track "r", as its
// command reads it.
func trainPrompt(t *testing.T, f *fixture, handle string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(f.svc.trainDir("r", handle), "prompt.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
