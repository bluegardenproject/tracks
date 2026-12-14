package hooks

import (
	"encoding/json"
	"strings"

	"github.com/bluegardenproject/tracks/internal/shellx"
)

// HintCommand is the PreToolUse hook command, for the MCP tools of the
// agent of track id, that adds a hint when a train covers the server
// called: program is the tracks command.
func HintCommand(program, id string) string {
	return shellx.Quote(program) + " hook --train-hint --track " + shellx.Quote(id)
}

// HintCall is the MCP tool of a hint hook's input worth asking the daemon
// about: not a tool of another kind, nor one of Tracks' own server. ok is
// false for those.
func HintCall(p Payload) (tool string, ok bool) {
	if !strings.HasPrefix(p.Tool, "mcp__") || strings.HasPrefix(p.Tool, "mcp__"+MCPServer+"__") {
		return "", false
	}
	return p.Tool, true
}

// HintReply is Claude's reply to a PreToolUse hook that only adds hint to
// the agent's context: no permission decision, so the call goes on as it
// would without the hook. "" for no hint.
func HintReply(hint string) string {
	if hint == "" {
		return ""
	}
	b, _ := json.Marshal(map[string]any{"hookSpecificOutput": map[string]any{
		"hookEventName":     "PreToolUse",
		"additionalContext": hint,
	}})
	return string(b)
}
