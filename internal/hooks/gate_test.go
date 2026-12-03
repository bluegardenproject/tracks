package hooks

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestMCPAllowed(t *testing.T) {
	allow := []string{"mcp__claude_ai_Datadog", "mcp__sentry"}
	tests := []struct {
		tool string
		want bool
	}{
		{"mcp__tracks__relay_who", true},
		{"mcp__tracks__relay_send", true},
		{"mcp__claude_ai_Datadog__search_datadog_logs", true},
		{"mcp__claude_ai_Datadog__list_datadog_skills", true},
		{"mcp__sentry__get_issue", true},
		{"mcp__easel__chart", false},
		{"mcp__figma__get_design_context", false},
		{"mcp__claude_ai_Slack__slack_send_message", false},
		{"mcp__sentry_eu__get_issue", false},
		{"mcp__claude_ai_Datadog", false},
		{"mcp__trackstwo__x", false},
		{"mcp__tracks", false},
		{"mcp__", false},
		{"Read", true},
		{"ToolSearch", true},
		{"", true},
	}
	for _, tt := range tests {
		if got := MCPAllowed(tt.tool, allow); got != tt.want {
			t.Errorf("MCPAllowed(%q) = %v, want %v", tt.tool, got, tt.want)
		}
	}
	if MCPAllowed("mcp__figma__x", nil) {
		t.Error("an empty allowlist lets a foreign server through")
	}
}

func TestGateDecide(t *testing.T) {
	g := MCPGate{Allow: []string{"mcp__claude_ai_Datadog"}, Requires: []string{"datadog"}}
	if got := g.Decide(Payload{Tool: "mcp__tracks__relay_who"}); got != "" {
		t.Errorf("Tracks' tool: %q, want no reply", got)
	}
	if got := g.Decide(Payload{Tool: "mcp__claude_ai_Datadog__search_datadog_logs"}); got != "" {
		t.Errorf("required server's tool: %q, want no reply", got)
	}
	reply := g.Decide(Payload{Tool: "mcp__easel__chart"})
	var out struct {
		Specific struct {
			Event    string `json:"hookEventName"`
			Decision string `json:"permissionDecision"`
			Reason   string `json:"permissionDecisionReason"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(reply), &out); err != nil {
		t.Fatalf("deny reply %q: %v", reply, err)
	}
	s := out.Specific
	if s.Event != "PreToolUse" || s.Decision != "deny" || !strings.Contains(s.Reason, "mcp__easel__chart") || !strings.Contains(s.Reason, "requires_mcp (datadog") {
		t.Errorf("deny = %+v", s)
	}
	if !strings.Contains(g.DenyUnreadable(), `"permissionDecision":"deny"`) {
		t.Errorf("DenyUnreadable = %q", g.DenyUnreadable())
	}
}

func TestInstallTrainGate(t *testing.T) {
	dir := t.TempDir()
	gate := &MCPGate{Allow: []string{"mcp__claude_ai_Datadog"}, Requires: []string{"datadog"}}
	settings, mcpConfig, err := InstallTrain(dir, "claude", "", "/state/daemon.sock", "/state/bin/tracks", gate)
	if err != nil || mcpConfig == "" {
		t.Fatalf("InstallTrain: %q, %v", mcpConfig, err)
	}
	var s struct {
		Hooks       map[string][]claudeMatcher `json:"hooks"`
		Permissions struct {
			Allow []string `json:"allow"`
		} `json:"permissions"`
	}
	readJSON(t, settings, &s)
	pre := s.Hooks["PreToolUse"]
	want := "'/state/bin/tracks' hook --mcp-gate '" + filepath.Join(dir, "mcp-gate.json") + "'"
	if len(s.Hooks) != 1 || len(pre) != 1 || pre[0].Matcher != "mcp__.*" || pre[0].Hooks[0].Command != want {
		t.Errorf("hooks = %+v, want the one MCP gate %q", s.Hooks, want)
	}
	if len(s.Permissions.Allow) != 2 || s.Permissions.Allow[0] != "mcp__tracks" || s.Permissions.Allow[1] != "mcp__claude_ai_Datadog" {
		t.Errorf("allow = %v", s.Permissions.Allow)
	}
	got, err := LoadMCPGate(filepath.Join(dir, "mcp-gate.json"))
	if err != nil || len(got.Allow) != 1 || got.Allow[0] != "mcp__claude_ai_Datadog" || got.Requires[0] != "datadog" {
		t.Errorf("gate file = %+v, %v", got, err)
	}

	// With the status hooks too, the gate is a second PreToolUse entry.
	dir = t.TempDir()
	settings, _, err = InstallTrain(dir, "claude", Command("/bin/tracks", "claude", "t1"), "", "/bin/tracks", gate)
	if err != nil {
		t.Fatal(err)
	}
	s.Hooks = nil
	readJSON(t, settings, &s)
	if len(s.Hooks["PreToolUse"]) != 2 || len(s.Hooks) != len(claudeHooks) {
		t.Errorf("hooks = %+v", s.Hooks)
	}

	// No gate: no PreToolUse hook and no file, as before.
	dir = t.TempDir()
	settings, _, err = InstallTrain(dir, "claude", "", "", "/bin/tracks", nil)
	if err != nil {
		t.Fatal(err)
	}
	b := readFile(t, settings)
	if strings.Contains(b, "hooks") || strings.Contains(b, "mcp-gate") {
		t.Errorf("settings without a gate = %s", b)
	}
}
