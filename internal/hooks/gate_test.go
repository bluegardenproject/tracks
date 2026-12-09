package hooks

import (
	"encoding/json"
	"path/filepath"
	"slices"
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
	if got := g.Decide(Payload{}); !strings.Contains(got, `"permissionDecision":"deny"`) {
		t.Errorf("an input without a tool name: %q, want a denial", got)
	}
	if !strings.Contains(g.DenyUnreadable(), `"permissionDecision":"deny"`) {
		t.Errorf("DenyUnreadable = %q", g.DenyUnreadable())
	}
}

func TestGateLimits(t *testing.T) {
	const eu = "mcp__claude_ai_Mixpanel_EU_MCP_For_Agent_Intent_Platform"
	g := MCPGate{
		Allow:    []string{"mcp__claude_ai_Datadog", "mcp__claude_ai_Mixpanel", eu},
		Requires: []string{"datadog", "Mixpanel", "Mixpanel EU MCP (For Agent Intent & Platform)"},
		Limits:   map[string][]string{"mcp__claude_ai_Mixpanel": {"Run-Query", "Get-Events"}},
	}
	tests := []struct {
		tool string
		want bool
	}{
		{"mcp__claude_ai_Mixpanel__Run-Query", true},
		{"mcp__claude_ai_Mixpanel__Get-Events", true},
		{"mcp__claude_ai_Mixpanel__Delete-Dashboard", false},
		{"mcp__claude_ai_Mixpanel__run-query", false},
		{"mcp__claude_ai_Mixpanel__Run-Query-More", false},
		{"mcp__claude_ai_Mixpanel__", false},
		{eu + "__Delete-Dashboard", true},
		{"mcp__claude_ai_Datadog__search_datadog_logs", true},
		{"mcp__tracks__relay_send", true},
		{"mcp__figma__x", false},
	}
	for _, tt := range tests {
		if got := g.allows(tt.tool); got != tt.want {
			t.Errorf("allows(%q) = %v, want %v", tt.tool, got, tt.want)
		}
	}
	wantRules := []string{"mcp__claude_ai_Datadog", "mcp__claude_ai_Mixpanel__Run-Query", "mcp__claude_ai_Mixpanel__Get-Events", eu}
	if got := g.allowRules(); !slices.Equal(got, wantRules) {
		t.Errorf("allowRules = %v, want %v", got, wantRules)
	}
	if got := g.Decide(Payload{Tool: "mcp__claude_ai_Mixpanel__Run-Query"}); got != "" {
		t.Errorf("an allowed tool: %q", got)
	}
	reply := g.Decide(Payload{Tool: "mcp__claude_ai_Mixpanel__Delete-Dashboard"})
	for _, want := range []string{`"permissionDecision":"deny"`, "mcp__claude_ai_Mixpanel__Delete-Dashboard", "doesn't allow that tool of claude_ai_Mixpanel", "Run-Query, Get-Events"} {
		if !strings.Contains(reply, want) {
			t.Errorf("denial %q lacks %q", reply, want)
		}
	}
	if got := g.Decide(Payload{Tool: "mcp__figma__x"}); !strings.Contains(got, "requires_mcp") {
		t.Errorf("a foreign server's denial: %q", got)
	}

	dir := t.TempDir()
	settings, _, err := InstallTrain(dir, "claude", "", "", "/bin/tracks", &g, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var st struct {
		Permissions struct {
			Allow []string `json:"allow"`
		} `json:"permissions"`
	}
	readJSON(t, settings, &st)
	if want := append([]string{"mcp__tracks"}, wantRules...); !slices.Equal(st.Permissions.Allow, want) {
		t.Errorf("allow = %v, want %v", st.Permissions.Allow, want)
	}
	got, err := LoadMCPGate(filepath.Join(dir, "mcp-gate.json"))
	if err != nil || !slices.Equal(got.Limits["mcp__claude_ai_Mixpanel"], []string{"Run-Query", "Get-Events"}) {
		t.Errorf("gate file = %+v, %v", got, err)
	}
}

func TestGateLongestPrefix(t *testing.T) {
	g := MCPGate{
		Allow:  []string{"mcp__foo", "mcp__foo__eu_"},
		Limits: map[string][]string{"mcp__foo": {"a"}},
	}
	for tool, want := range map[string]bool{
		"mcp__foo__a":          true,
		"mcp__foo__b":          false,
		"mcp__foo__eu___query": true,
		"mcp__foo__eu___a":     true,
	} {
		if got := g.allows(tool); got != want {
			t.Errorf("allows(%q) = %v, want %v", tool, got, want)
		}
	}
	g.Limits = map[string][]string{"mcp__foo__eu_": {"query"}}
	for tool, want := range map[string]bool{
		"mcp__foo__anything":   true,
		"mcp__foo__eu___query": true,
		"mcp__foo__eu___other": false,
	} {
		if got := g.allows(tool); got != want {
			t.Errorf("limited eu: allows(%q) = %v, want %v", tool, got, want)
		}
	}
}

func TestMCPWait(t *testing.T) {
	tests := []struct {
		allow []string
		want  int
	}{
		{[]string{"mcp__claude_ai_Datadog"}, ConnectorWait},
		{[]string{"mcp__sentry", "mcp__claude_ai_Slack"}, ConnectorWait},
		{[]string{"mcp__sentry", "mcp__figma"}, 0},
		{[]string{"mcp__claude_aiish"}, 0},
		{nil, 0},
	}
	for _, tt := range tests {
		if got := MCPWait(tt.allow); got != tt.want {
			t.Errorf("MCPWait(%v) = %d, want %d", tt.allow, got, tt.want)
		}
	}
	if got := WaitCommand("/bin/tracks dir/tracks", 5); got != "'/bin/tracks dir/tracks' hook --mcp-wait 5" {
		t.Errorf("WaitCommand = %q", got)
	}
}

func TestInstallTrainGate(t *testing.T) {
	dir := t.TempDir()
	gate := &MCPGate{Allow: []string{"mcp__claude_ai_Datadog"}, Requires: []string{"datadog"}}
	settings, mcpConfig, err := InstallTrain(dir, "claude", "", "/state/daemon.sock", "/state/bin/tracks", gate, nil, nil)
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
	if len(s.Hooks) != 2 || len(pre) != 1 || pre[0].Matcher != "mcp__.*" || pre[0].Hooks[0].Command != want {
		t.Errorf("hooks = %+v, want the MCP gate %q and the connector wait", s.Hooks, want)
	}
	start := s.Hooks["SessionStart"]
	if len(start) != 1 || start[0].Matcher != "startup" || start[0].Hooks[0].Command != "'/state/bin/tracks' hook --mcp-wait 5" ||
		start[0].Hooks[0].Timeout != ConnectorWait+Timeout {
		t.Errorf("SessionStart = %+v, want the %ds connector wait", start, ConnectorWait)
	}
	if len(s.Permissions.Allow) != 2 || s.Permissions.Allow[0] != "mcp__tracks" || s.Permissions.Allow[1] != "mcp__claude_ai_Datadog" {
		t.Errorf("allow = %v", s.Permissions.Allow)
	}
	got, err := LoadMCPGate(filepath.Join(dir, "mcp-gate.json"))
	if err != nil || len(got.Allow) != 1 || got.Allow[0] != "mcp__claude_ai_Datadog" || got.Requires[0] != "datadog" {
		t.Errorf("gate file = %+v, %v", got, err)
	}

	// Local servers connect in time: the gate only.
	dir = t.TempDir()
	settings, _, err = InstallTrain(dir, "claude", "", "", "/bin/tracks", &MCPGate{Allow: []string{"mcp__sentry"}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.Hooks = nil
	readJSON(t, settings, &s)
	if _, ok := s.Hooks["SessionStart"]; len(s.Hooks) != 1 || ok {
		t.Errorf("hooks for a local server = %+v, want the gate only", s.Hooks)
	}

	// With the status hooks too, the gate is a second PreToolUse entry.
	dir = t.TempDir()
	settings, _, err = InstallTrain(dir, "claude", Command("/bin/tracks", "claude", "t1"), "", "/bin/tracks", gate, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.Hooks = nil
	readJSON(t, settings, &s)
	if len(s.Hooks["PreToolUse"]) != 2 || len(s.Hooks["SessionStart"]) != 1 || len(s.Hooks) != len(claudeHooks)+1 {
		t.Errorf("hooks = %+v", s.Hooks)
	}

	// No gate: no PreToolUse hook and no file, as before.
	dir = t.TempDir()
	settings, _, err = InstallTrain(dir, "claude", "", "", "/bin/tracks", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	b := readFile(t, settings)
	if strings.Contains(b, "hooks") || strings.Contains(b, "mcp-gate") {
		t.Errorf("settings without a gate = %s", b)
	}
}

func TestInstallTrainReadRules(t *testing.T) {
	rules := []string{"Read(//plugins/datadog/**)"}
	settings, _, err := InstallTrain(t.TempDir(), "claude", "", "", "/bin/tracks", &MCPGate{Allow: []string{"mcp__sentry"}}, rules, nil)
	if err != nil {
		t.Fatal(err)
	}
	var st struct {
		Permissions struct {
			Allow []string `json:"allow"`
		} `json:"permissions"`
	}
	readJSON(t, settings, &st)
	if want := []string{"mcp__tracks", "mcp__sentry", rules[0]}; !slices.Equal(st.Permissions.Allow, want) {
		t.Errorf("allow = %v, want %v", st.Permissions.Allow, want)
	}
}
