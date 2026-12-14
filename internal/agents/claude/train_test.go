package claude

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/agents"
)

func TestMCPToolPrefix(t *testing.T) {
	tests := map[string]string{
		"figma":                   "mcp__figma",
		"datadog":                 "mcp__datadog",
		"my-server_1":             "mcp__my-server_1",
		"claude.ai Datadog":       "mcp__claude_ai_Datadog",
		"claude.ai Atlassian MCP": "mcp__claude_ai_Atlassian_MCP",
		"claude.ai Google Drive":  "mcp__claude_ai_Google_Drive",
		"claude.ai Mixpanel EU MCP (For Agent Intent &  Platform)": "mcp__claude_ai_Mixpanel_EU_MCP_For_Agent_Intent_Platform",
		"claude.ai Mixpanel": "mcp__claude_ai_Mixpanel",
		"my server (a&b)":    "mcp__my_server__a_b_",
	}
	for in, want := range tests {
		if got := MCPToolPrefix(in); got != want {
			t.Errorf("MCPToolPrefix(%q) = %q, want %q", in, got, want)
		}
	}
}

const eu = "Mixpanel EU MCP (For Agent Intent & Platform)"

func TestMatchMCPServer(t *testing.T) {
	cases := []struct {
		req  string
		name string
		want bool
	}{
		{"datadog", "datadog", true},
		{"datadog", "Datadog", true},
		{"datadog", "claude.ai Datadog", true},
		{"datadog", "claude.ai datadog", true},
		{"datadog", "claude.ai Slack", false},
		{"datadog", "figma", false},
		{"datadog", "datadog-eu", false},
		{eu, "claude.ai " + eu, true},
		{eu, "claude.ai Mixpanel EU MCP (For Agent Intent &  Platform)", true},
		{"mixpanel eu mcp (for agent intent & platform)", "claude.ai " + eu, true},
		{"  Mixpanel\tEU MCP (For Agent Intent &   Platform) ", "claude.ai " + eu, true},
		{"claude.ai " + eu, "claude.ai " + eu, true},
		{eu, "claude.ai Mixpanel", false},
		{"Mixpanel", "claude.ai Mixpanel", true},
		{"Mixpanel", "claude.ai " + eu, false},
		{"Mixpanel EU MCP", "claude.ai " + eu, false},
	}
	for _, tc := range cases {
		got := MatchMCPServer(tc.req, agents.MCPServer{Name: tc.name})
		if got != tc.want {
			t.Errorf("MatchMCPServer(%q, %q) = %v, want %v", tc.req, tc.name, got, tc.want)
		}
	}
}

func TestResolveMCP(t *testing.T) {
	servers := []agents.MCPServer{
		{Name: "figma", Status: "✔ Connected", State: agents.MCPReady},
		{Name: "claude.ai Datadog", Status: "✔ Connected", State: agents.MCPReady},
		{Name: "claude.ai Slack", Status: "✔ Connected", State: agents.MCPReady},
		{Name: "claude.ai Allium", Status: "! Needs authentication", State: agents.MCPAttention},
	}

	allowed, disallowed, err := ResolveMCP([]string{"datadog"}, servers)
	if err != nil {
		t.Fatalf("ResolveMCP: %v", err)
	}
	if !slices.Equal(allowed, []string{"mcp__claude_ai_Datadog"}) {
		t.Errorf("allowed = %v, want [mcp__claude_ai_Datadog]", allowed)
	}
	wantDisallowed := []string{"mcp__claude_ai_Allium", "mcp__claude_ai_Slack", "mcp__figma"}
	if !slices.Equal(disallowed, wantDisallowed) {
		t.Errorf("disallowed = %v, want %v", disallowed, wantDisallowed)
	}

	// Missing server is refused.
	if _, _, err := ResolveMCP([]string{"sentry"}, servers); err == nil || !strings.Contains(err.Error(), "sentry") {
		t.Errorf("missing server err = %v, want error naming sentry", err)
	}

	// Unauthenticated server is refused.
	if _, _, err := ResolveMCP([]string{"allium"}, servers); err == nil || !strings.Contains(err.Error(), "Needs authentication") {
		t.Errorf("unauthenticated server err = %v, want error saying Needs authentication", err)
	}

	// No required servers blocks all configured servers.
	allowed, disallowed, err = ResolveMCP(nil, servers)
	if err != nil {
		t.Fatalf("ResolveMCP(nil): %v", err)
	}
	if len(allowed) != 0 || len(disallowed) != 4 {
		t.Errorf("ResolveMCP(nil) = %v, %v; want 0 allowed, 4 disallowed", allowed, disallowed)
	}
}

func TestResolveMCPTwoConnectorsOfOneProduct(t *testing.T) {
	servers := []agents.MCPServer{
		{Name: "claude.ai Mixpanel", Status: "✔ Connected", State: agents.MCPReady},
		{Name: "claude.ai Mixpanel EU MCP (For Agent Intent &  Platform)", Status: "✔ Connected", State: agents.MCPReady},
		{Name: "claude.ai Slack", Status: "✔ Connected", State: agents.MCPReady},
	}
	const us, euPrefix = "mcp__claude_ai_Mixpanel", "mcp__claude_ai_Mixpanel_EU_MCP_For_Agent_Intent_Platform"
	tests := []struct {
		name       string
		required   []string
		allowed    []string
		disallowed []string
	}{
		{"EU only", []string{eu}, []string{euPrefix}, []string{us, "mcp__claude_ai_Slack"}},
		{"US only", []string{"Mixpanel"}, []string{us}, []string{euPrefix, "mcp__claude_ai_Slack"}},
		{"both", []string{"Mixpanel", eu}, []string{us, euPrefix}, []string{"mcp__claude_ai_Slack"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			allowed, disallowed, err := ResolveMCP(tc.required, servers)
			if err != nil {
				t.Fatalf("ResolveMCP: %v", err)
			}
			if !slices.Equal(allowed, tc.allowed) || !slices.Equal(disallowed, tc.disallowed) {
				t.Errorf("allowed %v, disallowed %v; want %v, %v", allowed, disallowed, tc.allowed, tc.disallowed)
			}
		})
	}
	if _, _, err := ResolveMCP([]string{"Mixpanel EU"}, servers); err == nil {
		t.Error("a name that is only part of the connector's matched it")
	}
}

func TestMCPToolLimits(t *testing.T) {
	servers := []agents.MCPServer{
		{Name: "claude.ai Mixpanel", State: agents.MCPReady},
		{Name: "claude.ai Mixpanel EU MCP (For Agent Intent &  Platform)", State: agents.MCPReady},
	}
	got := MCPToolLimits(map[string][]string{
		"Mixpanel": {"Run-Query"},
		eu:         {"Get-Events", "Run-Query"},
		"missing":  {"x"},
	}, servers)
	want := map[string][]string{
		"mcp__claude_ai_Mixpanel":                                  {"Run-Query"},
		"mcp__claude_ai_Mixpanel_EU_MCP_For_Agent_Intent_Platform": {"Get-Events", "Run-Query"},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("MCPToolLimits = %v, want %v", got, want)
	}
	both := MCPToolLimits(map[string][]string{"Mixpanel": {"a", "b"}, "claude.ai Mixpanel": {"b", "c"}}, servers)
	if fmt.Sprint(both) != "map[mcp__claude_ai_Mixpanel:[b]]" {
		t.Errorf("two limits on one server = %v, want their overlap", both)
	}
	if got := MCPToolLimits(nil, servers); got != nil {
		t.Errorf("no limits = %v", got)
	}
}

func TestTrainLine(t *testing.T) {
	cmd := string(TrainLine("claude", "sonnet", "/tmp/settings.json", "/tmp/mcp.json", "/tmp/brief.md", "investigate errors", "read", false, []string{"mcp__claude_ai_Slack", "mcp__figma"}))
	for _, want := range []string{
		"'claude'",
		"'investigate errors'",
		"--permission-mode 'default'",
		"--setting-sources 'user'",
		"--tools 'Read,Grep,Glob,ToolSearch'",
		"--disallowedTools 'Edit,Write,NotebookEdit,Bash,ExitPlanMode,mcp__claude_ai_Slack,mcp__figma'",
		"--mcp-config '/tmp/mcp.json'",
		"--append-system-prompt-file '/tmp/brief.md'",
		"--model 'sonnet'",
		"--settings '/tmp/settings.json'",
	} {
		if !strings.Contains(cmd, want) {
			t.Errorf("TrainLine missing %q:\n%s", want, cmd)
		}
	}
	if strings.Contains(cmd, "--add-dir") {
		t.Errorf("TrainLine must not pass --add-dir, which makes Claude Code ask to trust the folder:\n%s", cmd)
	}
	if strings.Contains(cmd, "--strict-mcp-config") {
		t.Errorf("TrainLine must not pass --strict-mcp-config:\n%s", cmd)
	}
	if strings.Contains(cmd, "--permission-mode 'plan'") {
		t.Errorf("TrainLine must not use plan mode:\n%s", cmd)
	}
}

func TestTrainLineWithAShell(t *testing.T) {
	cmd := string(TrainLine("claude", "sonnet", "/tmp/settings.json", "/tmp/mcp.json", "/tmp/brief.md", "review", "read", true, []string{"mcp__figma"}))
	for _, want := range []string{
		"--tools 'Read,Grep,Glob,ToolSearch,Bash'",
		"--disallowedTools 'Edit,Write,NotebookEdit,ExitPlanMode,mcp__figma'",
		"--permission-mode 'default'",
	} {
		if !strings.Contains(cmd, want) {
			t.Errorf("TrainLine with a shell missing %q:\n%s", want, cmd)
		}
	}
	if strings.Contains(cmd, "Bash,ExitPlanMode") {
		t.Errorf("Bash is still denied:\n%s", cmd)
	}
}

func TestToolOfServer(t *testing.T) {
	tests := []struct {
		req, tool string
		want      bool
	}{
		{"datadog", "mcp__datadog__query", true},
		{"datadog", "mcp__claude_ai_Datadog__search_datadog_logs", true},
		{"claude.ai Datadog", "mcp__claude_ai_Datadog__search_datadog_logs", true},
		{"Datadog", "mcp__datadog__query", true},
		{"  claude.ai   Datadog ", "mcp__claude_ai_Datadog__x", true},
		{"Claude.ai Mixpanel EU MCP (For Agent Intent & Platform)", "mcp__claude_ai_Mixpanel_EU_MCP_For_Agent_Intent_Platform__Run-Query", true},
		{eu, "mcp__claude_ai_Mixpanel_EU_MCP_For_Agent_Intent_Platform__Run-Query", true},
		{"Mixpanel", "mcp__claude_ai_Mixpanel_EU_MCP_For_Agent_Intent_Platform__Run-Query", false},
		{"datadog", "mcp__claude_ai_Datadog", false},
		{"datadog", "mcp__datadogs__query", false},
		{"datadog", "Bash", false},
	}
	for _, tt := range tests {
		if got := ToolOfServer(tt.req, tt.tool); got != tt.want {
			t.Errorf("ToolOfServer(%q, %q) = %v, want %v", tt.req, tt.tool, got, tt.want)
		}
	}
}
