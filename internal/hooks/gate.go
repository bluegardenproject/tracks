package hooks

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/bluegardenproject/tracks/internal/shellx"
)

// MCPGate is the allowlist of a plugin train's MCP tools: Tracks' own
// server and the servers its plugin requires. Every other MCP tool is
// denied, however Claude Code came to know the server.
type MCPGate struct {
	// Allow is the tool-name prefix of each allowed server, such as
	// "mcp__claude_ai_Datadog".
	Allow []string `json:"allow"`
	// Requires names the plugin's requires_mcp, for the denial's reason.
	Requires []string `json:"requires"`
}

const gateFile = "mcp-gate.json"

// ConnectorPrefix starts the tool-name prefix of every claude.ai
// connector ("claude.ai Datadog" -> "mcp__claude_ai_Datadog").
const ConnectorPrefix = "mcp__claude_ai_"

// ConnectorWait is how long a train's first turn waits for claude.ai
// connectors: they start connecting about a second after launch and take
// about three to finish, while the first turn runs after under one, so
// its tools would be missing.
const ConnectorWait = 5

// MCPWait is the seconds to hold a train's first turn so the servers
// behind the allowed prefixes are connected: ConnectorWait when one is a
// claude.ai connector, 0 for local servers, which connect in time.
func MCPWait(allow []string) int {
	for _, prefix := range allow {
		if strings.HasPrefix(prefix, ConnectorPrefix) {
			return ConnectorWait
		}
	}
	return 0
}

// WaitCommand is the SessionStart hook command that holds the first turn
// for seconds: program is the tracks command.
func WaitCommand(program string, seconds int) string {
	return shellx.Quote(program) + " hook --mcp-wait " + strconv.Itoa(seconds)
}

// MCPAllowed reports whether tool may be called: a tool that isn't an
// MCP tool, one of Tracks' own, or one of an allowed server's.
func MCPAllowed(tool string, allow []string) bool {
	if !strings.HasPrefix(tool, "mcp__") {
		return true
	}
	if strings.HasPrefix(tool, "mcp__"+MCPServer+"__") {
		return true
	}
	for _, prefix := range allow {
		if strings.HasPrefix(tool, prefix+"__") {
			return true
		}
	}
	return false
}

// GateCommand is the hook command that enforces the gate in the file
// under dir that InstallTrain wrote: program is the tracks command.
func GateCommand(program, dir string) string {
	return shellx.Quote(program) + " hook --mcp-gate " + shellx.Quote(filepath.Join(dir, gateFile))
}

// Decide is the PreToolUse reply for p under g: "" to let the call
// through, or Claude's JSON denying it with a reason naming the
// plugin's requires_mcp. The gate only sees MCP tools, so an input
// without a tool name is denied.
func (g MCPGate) Decide(p Payload) string {
	if p.Tool == "" {
		return g.DenyUnreadable()
	}
	if MCPAllowed(p.Tool, g.Allow) {
		return ""
	}
	return g.deny(p.Tool)
}

func (g MCPGate) deny(tool string) string {
	allowed := "Tracks' own tools"
	if len(g.Requires) > 0 {
		allowed = strings.Join(g.Requires, ", ") + " and Tracks' own tools"
	}
	if tool == "" {
		tool = "this tool"
	}
	reason := fmt.Sprintf("%s is denied: this train may only call the MCP tools of its plugin's requires_mcp (%s).", tool, allowed)
	b, _ := json.Marshal(map[string]any{"hookSpecificOutput": map[string]any{
		"hookEventName":            "PreToolUse",
		"permissionDecision":       "deny",
		"permissionDecisionReason": reason,
	}})
	return string(b)
}

// DenyUnreadable is the reply when the hook's input can't be read: a
// gate that can't tell what is called denies it.
func (g MCPGate) DenyUnreadable() string { return g.deny("") }

// LoadMCPGate reads the gate file at path.
func LoadMCPGate(path string) (MCPGate, error) {
	var g MCPGate
	b, err := os.ReadFile(path)
	if err != nil {
		return g, err
	}
	return g, json.Unmarshal(b, &g)
}
