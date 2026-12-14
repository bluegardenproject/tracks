package claude

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/bluegardenproject/tracks/internal/agents"
)

// MCPToolPrefix returns Claude Code's tool-name prefix for an MCP
// server as `claude mcp list` names it: "mcp__" followed by the name
// with every character outside [A-Za-z0-9_-] replaced by '_'. For a
// claude.ai connector, runs of '_' become one and none start or end the
// name. For example, "figma" -> "mcp__figma",
// "claude.ai Datadog" -> "mcp__claude_ai_Datadog" and
// "claude.ai Mixpanel EU MCP (For Agent Intent &  Platform)" ->
// "mcp__claude_ai_Mixpanel_EU_MCP_For_Agent_Intent_Platform".
func MCPToolPrefix(serverName string) string {
	var b strings.Builder
	b.Grow(len("mcp__") + len(serverName))
	b.WriteString("mcp__")
	for i := 0; i < len(serverName); i++ {
		c := serverName[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
			b.WriteByte(c)
		} else {
			b.WriteByte('_')
		}
	}
	name := b.String()
	if strings.HasPrefix(serverName, connectorPrefix) {
		name = "mcp__" + strings.Trim(squeezeUnderscores(name[len("mcp__"):]), "_")
	}
	return name
}

const connectorPrefix = "claude.ai "

func squeezeUnderscores(s string) string {
	for strings.Contains(s, "__") {
		s = strings.ReplaceAll(s, "__", "_")
	}
	return s
}

// MatchMCPServer reports whether srv satisfies a plugin's requires_mcp
// entry req: either a server named req or a claude.ai connector named
// "claude.ai <req>". Case and runs of whitespace don't matter, as Claude
// Code prints connector names with varying spacing.
func MatchMCPServer(req string, srv agents.MCPServer) bool {
	name, want := normalizeMCPName(srv.Name), normalizeMCPName(req)
	return name == want || name == connectorPrefix+want
}

// ToolOfServer reports whether tool, the name of an MCP tool, is one of
// a server that satisfies a plugin's requires_mcp entry req, matched as
// MatchMCPServer does: a server named req or the claude.ai connector of
// that name, without telling them apart by case.
func ToolOfServer(req, tool string) bool {
	tool = strings.ToLower(tool)
	for _, name := range []string{req, connectorPrefix + req} {
		if strings.HasPrefix(tool, strings.ToLower(MCPToolPrefix(strings.Join(strings.Fields(name), " ")))+"__") {
			return true
		}
	}
	return false
}

func normalizeMCPName(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// ResolveMCP matches a plugin train's required MCP servers against the
// servers configured in Claude Code. It returns the Claude tool-name
// prefixes to allow (for required servers) and to disallow (every other
// configured server). A required server that is missing or not ready
// (such as needing authentication) returns an error naming it.
func ResolveMCP(required []string, servers []agents.MCPServer) (allowed, disallowed []string, err error) {
	kept := make([]bool, len(servers))
	for _, req := range required {
		matchIdx := matchServer(req, servers)
		if matchIdx < 0 {
			return nil, nil, fmt.Errorf("MCP server %q is required by this train, but isn't configured in Claude Code", req)
		}
		srv := servers[matchIdx]
		if srv.State != agents.MCPReady {
			status := srv.Status
			if status == "" {
				status = "not ready"
			}
			return nil, nil, fmt.Errorf("MCP server %q (%s) isn't ready: %s", req, srv.Name, status)
		}
		kept[matchIdx] = true
		prefix := MCPToolPrefix(srv.Name)
		if !slices.Contains(allowed, prefix) {
			allowed = append(allowed, prefix)
		}
	}
	for i, srv := range servers {
		if kept[i] {
			continue
		}
		prefix := MCPToolPrefix(srv.Name)
		if prefix == "mcp__tracks" || slices.Contains(allowed, prefix) {
			continue
		}
		if !slices.Contains(disallowed, prefix) {
			disallowed = append(disallowed, prefix)
		}
	}
	slices.Sort(allowed)
	slices.Sort(disallowed)
	return allowed, disallowed, nil
}

// matchServer is the index of the server that satisfies req, preferring
// one that is ready, or -1.
func matchServer(req string, servers []agents.MCPServer) int {
	idx := -1
	for i, srv := range servers {
		if !MatchMCPServer(req, srv) {
			continue
		}
		if idx < 0 || (servers[idx].State != agents.MCPReady && srv.State == agents.MCPReady) {
			idx = i
		}
	}
	return idx
}

// MCPToolLimits maps the tool-name prefix of each server that tools
// limits to the tools it may use. limits is keyed by requires_mcp
// entry; an entry no server matches is left out, as ResolveMCP refuses it.
func MCPToolLimits(limits map[string][]string, servers []agents.MCPServer) map[string][]string {
	var out map[string][]string
	for _, req := range slices.Sorted(maps.Keys(limits)) {
		i := matchServer(req, servers)
		if i < 0 {
			continue
		}
		if out == nil {
			out = map[string][]string{}
		}
		prefix := MCPToolPrefix(servers[i].Name)
		if prev, ok := out[prefix]; ok {
			out[prefix] = slices.DeleteFunc(prev, func(t string) bool { return !slices.Contains(limits[req], t) })
			continue
		}
		out[prefix] = slices.Clone(limits[req])
	}
	return out
}

// TrainLine builds the Claude Code command line for a plugin train.
//
// Unlike ReviewerLine, a plugin train runs WITHOUT --strict-mcp-config
// (which hides claude.ai connectors) and WITHOUT --permission-mode plan
// (which blocks mcp__tracks__* tool calls even when allowed in settings).
// For permissions == "read", writes and shell access are denied via
// --tools Read,Grep,Glob,ToolSearch and --disallowedTools Edit,Write,NotebookEdit,Bash,ExitPlanMode,
// together with every non-required MCP server in disallowedMCP. ToolSearch
// stays: Claude Code defers the tools of large MCP servers, which the
// train reaches only through it. The plugin's own folder isn't given with
// --add-dir, which makes Claude Code ask whether to trust it on every
// start; the train's settings allow reading it instead (ReadRules).
//
// --setting-sources user keeps a repo's own settings (hooks, env, MCP
// servers) from loading in a train: its hooks and MCP config come through
// --settings and --mcp-config, which don't depend on it.
//
// With shell, the train also has Bash, for the git commands its PreToolUse
// hook (internal/gitgate) allows: the hook decides every call, and
// denies the rest with a reason, so Bash is never left to a prompt.
func TrainLine(program, model, settingsFile, mcpConfig, brief, promptFile, permissions string, shell bool, disallowedMCP []string) agents.CommandLine {
	line := agents.NewLine(program)
	line.PromptArg(promptFile)
	line.Set("--permission-mode", "default")
	line.Set("--setting-sources", "user")
	var disallowed []string
	if permissions == "read" {
		tools, shut := "Read,Grep,Glob,ToolSearch", []string{"Edit", "Write", "NotebookEdit", "Bash", "ExitPlanMode"}
		if shell {
			tools, shut = tools+",Bash", []string{"Edit", "Write", "NotebookEdit", "ExitPlanMode"}
		}
		line.Set("--tools", tools)
		disallowed = append(disallowed, shut...)
	}
	disallowed = append(disallowed, disallowedMCP...)
	if len(disallowed) > 0 {
		line.Set("--disallowedTools", strings.Join(disallowed, ","))
	}
	line.SetIf("--mcp-config", mcpConfig)
	line.Set("--append-system-prompt-file", brief)
	line.SetIf("--model", model)
	line.SetIf("--settings", settingsFile)
	return line.Build()
}
