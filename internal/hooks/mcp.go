package hooks

import (
	"os"
	"path/filepath"
)

// MCPServer is the name a track's agent knows Tracks' MCP server by.
const MCPServer = "tracks"

// InstallAgent writes what a track's agent starts with into dir: its
// hooks, as Install writes them, and Tracks' MCP server, which program
// runs as `program mcp`. It returns the hooks as the engine takes them
// and, for Claude, its --mcp-config file; Cursor's server is in the
// plugin. The reviewer gets Install's hooks only, and no server.
func InstallAgent(dir, engine, command, socket, program string) (hooks, mcpConfig string, err error) {
	return InstallTrain(dir, engine, command, socket, program, nil, nil)
}

// InstallSide is InstallAgent for a side track whose worktrees are in
// the folders within. Claude is also allowed
// its own force-push (PushRules), which a PreToolUse hook narrows to
// `git push --force-with-lease` of the worktree's branch to origin
// (DecidePush): for a repo that only allows rebase merges, where the
// branch can't be updated by merging.
func InstallSide(dir, engine, command, socket, program string, within []string) (hooks, mcpConfig string, err error) {
	return installTrain(dir, engine, command, socket, program, nil, nil, within, true)
}

// InstallTrain is InstallAgent for a plugin train. With a gate, Claude
// also allows its servers' tools and denies every other MCP tool in a
// PreToolUse hook, whose allowlist is in dir, and a SessionStart hook
// holds the first turn (MCPWait) until its claude.ai connectors are up.
// Claude is also allowed the permission rules in readRules, such as the
// reads of the plugin's folder.
func InstallTrain(dir, engine, command, socket, program string, gate *MCPGate, readRules []string) (hooks, mcpConfig string, err error) {
	return installTrain(dir, engine, command, socket, program, gate, readRules, nil, false)
}

func installTrain(dir, engine, command, socket, program string, gate *MCPGate, readRules, within []string, push bool) (hooks, mcpConfig string, err error) {
	allow := []string{"mcp__" + MCPServer}
	var extra trainHooks
	if push && engine == "claude" {
		allow = append(allow, PushRules...)
		extra.push = PushGateCommand(program, within)
	}
	if gate != nil && engine == "claude" {
		allow = append(allow, gate.allowRules()...)
		if err = writeJSON(filepath.Join(dir, gateFile), gate); err != nil {
			return "", "", err
		}
		extra.gate = GateCommand(program, dir)
		if extra.waitSecs = MCPWait(gate.Allow); extra.waitSecs > 0 {
			extra.wait = WaitCommand(program, extra.waitSecs)
		}
	}
	if engine == "claude" {
		allow = append(allow, readRules...)
	}
	if hooks, err = install(dir, engine, command, socket, allow, extra); err != nil {
		return "", "", err
	}
	switch engine {
	case "claude":
		mcpConfig = filepath.Join(dir, "claude-mcp.json")
		err = writeJSON(mcpConfig, claudeMCP(program))
	case "cursor":
		err = writeJSON(filepath.Join(hooks, ".mcp.json"), cursorMCP(program))
	}
	if err != nil {
		return "", "", err
	}
	return hooks, mcpConfig, nil
}

// claudeMCP is Claude's --mcp-config: the server inherits the pane's
// environment, its TRACKS_ID and TRACKS_AGENT_TOKEN.
func claudeMCP(program string) any {
	return map[string]any{"mcpServers": map[string]any{
		MCPServer: map[string]any{"type": "stdio", "command": program, "args": []string{"mcp"}},
	}}
}

// cursorMCP is the plugin's .mcp.json. Cursor gives a server little of
// its environment, so the config passes on what tracks mcp reads.
func cursorMCP(program string) any {
	env := map[string]string{}
	for _, name := range []string{"TRACKS_ID", "TRACKS_AGENT_TOKEN", "TRACKS_SOCKET_DIR"} {
		env[name] = "${env:" + name + "}"
	}
	return map[string]any{"mcpServers": map[string]any{
		MCPServer: map[string]any{"command": program, "args": []string{"mcp"}, "env": env},
	}}
}

// removeLegacyPlugin removes the plugin folder Cursor's hooks were in
// before it was named after Tracks' server: plugin-tracks-tracks.
func removeLegacyPlugin(dir string) { _ = os.RemoveAll(filepath.Join(dir, "cursor-plugin")) }
