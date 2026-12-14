package hooks

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/bluegardenproject/tracks/internal/shellx"
)

// Timeout is how long an agent waits for a hook, in seconds.
const Timeout = 5

// claudeHooks are the Claude events Tracks subscribes to, each with its
// matcher: a tool name or notification type, "" for all.
var claudeHooks = []struct{ event, matcher string }{
	{"PermissionRequest", ""},
	{"Elicitation", ""},
	{"PreToolUse", "AskUserQuestion|ExitPlanMode"},
	{"Notification", "permission_prompt|elicitation_dialog"},
	{"UserPromptSubmit", ""},
	{"PostToolUse", ""},
	{"PostToolUseFailure", ""},
	{"PermissionDenied", ""},
	{"ElicitationResult", ""},
	{"Stop", ""},
	{"StopFailure", ""},
}

// cursorHooks are the Cursor events Tracks subscribes to. The
// permission hooks (preToolUse, before*Execution) are left alone: a
// wrong answer there blocks the action or skips the user's approval.
var cursorHooks = []string{"beforeSubmitPrompt", "postToolUse", "postToolUseFailure", "stop",
	"afterShellExecution", "afterAgentResponse"}

// gateMatcher selects the tool calls an MCP gate sees: every MCP tool.
const gateMatcher = "mcp__.*"

// Command is the hook command for engine on track id: program is the
// tracks command.
func Command(program, engine, id string) string {
	return shellx.Quote(program) + " hook --engine " + engine + " --track " + id
}

// Install writes the files that give engine's agent on a track its
// hooks into dir, and returns what the agent is started with: Claude's
// settings file, or Cursor's plugin folder. command is the hook
// command; socket is the daemon's, "" for none.
func Install(dir, engine, command, socket string) (string, error) {
	return install(dir, engine, command, socket, nil, trainHooks{})
}

// trainHooks are the extra Claude hooks of a plugin train: the command
// that denies the MCP tools its gate refuses, the one that decides its
// Bash calls, the one that holds the first turn for wait seconds, and gh,
// the wrapper that runs outside the sandbox. A track's agent has hint
// instead: the command that hints at the train covering an MCP server.
// Empty ones are left out.
type trainHooks struct {
	gate     string
	git      string
	gh       string
	wait     string
	waitSecs int
	hint     string
}

// install is Install, with Claude allowed the tools allow names and given
// the extra hooks of a plugin train.
func install(dir, engine, command, socket string, allow []string, extra trainHooks) (string, error) {
	switch engine {
	case "claude":
		path := filepath.Join(dir, "claude-settings.json")
		settings := claudeSettings(command, socket, extra)
		if len(allow) > 0 {
			settings["permissions"] = map[string]any{"allow": allow}
		}
		return path, writeJSON(path, settings)
	case "cursor":
		// The folder names the plugin: its MCP server's id is
		// plugin-tracks-tracks.
		removeLegacyPlugin(dir)
		plugin := filepath.Join(dir, MCPServer)
		if err := writeJSON(filepath.Join(plugin, ".cursor-plugin", "plugin.json"), map[string]string{"name": "tracks-hooks"}); err != nil {
			return "", err
		}
		return plugin, writeJSON(filepath.Join(plugin, "hooks", "hooks.json"), cursorConfig(command))
	}
	return "", fmt.Errorf("no hooks for the engine %s", engine)
}

type claudeHandler struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	Timeout int    `json:"timeout"`
}

type claudeMatcher struct {
	Matcher string          `json:"matcher,omitempty"`
	Hooks   []claudeHandler `json:"hooks"`
}

// claudeSettings are the hooks and, with a socket, a sandbox exception
// for it: Claude's sandbox blocks Unix sockets, so the agent's tracks
// commands couldn't reach the daemon.
// With a gh wrapper (git: pr), the wrapper and its arguments run outside
// the sandbox: inside it gh can't read its login. The entry matches the
// command as the git gate rewrote it, and a chain stays sandboxed.
func claudeSettings(command, socket string, extra trainHooks) map[string]any {
	settings := map[string]any{}
	hooks := map[string][]claudeMatcher{}
	if command != "" {
		for _, h := range claudeHooks {
			hooks[h.event] = append(hooks[h.event], claudeMatcher{Matcher: h.matcher,
				Hooks: []claudeHandler{{Type: "command", Command: command, Timeout: Timeout}}})
		}
	}
	if extra.gate != "" {
		hooks["PreToolUse"] = append(hooks["PreToolUse"], claudeMatcher{Matcher: gateMatcher,
			Hooks: []claudeHandler{{Type: "command", Command: extra.gate, Timeout: Timeout}}})
	}
	if extra.hint != "" {
		hooks["PreToolUse"] = append(hooks["PreToolUse"], claudeMatcher{Matcher: gateMatcher,
			Hooks: []claudeHandler{{Type: "command", Command: extra.hint, Timeout: Timeout}}})
	}
	if extra.git != "" {
		hooks["PreToolUse"] = append(hooks["PreToolUse"], claudeMatcher{Matcher: gitGateMatcher,
			Hooks: []claudeHandler{{Type: "command", Command: extra.git, Timeout: Timeout}}})
	}
	if extra.wait != "" {
		hooks["SessionStart"] = append(hooks["SessionStart"], claudeMatcher{Matcher: "startup",
			Hooks: []claudeHandler{{Type: "command", Command: extra.wait, Timeout: extra.waitSecs + Timeout}}})
	}
	if len(hooks) > 0 {
		settings["hooks"] = hooks
	}
	sandbox := map[string]any{}
	if socket != "" {
		sandbox["network"] = map[string]any{"allowUnixSockets": []string{socket}}
	}
	if extra.gh != "" {
		sandbox["excludedCommands"] = []string{shellx.QuoteIfNeeded(extra.gh) + " *"}
	}
	if len(sandbox) > 0 {
		settings["sandbox"] = sandbox
	}
	return settings
}

type cursorHandler struct {
	Command string `json:"command"`
	Timeout int    `json:"timeout"`
}

func cursorConfig(command string) any {
	hooks := map[string][]cursorHandler{}
	for _, e := range cursorHooks {
		hooks[e] = []cursorHandler{{Command: command, Timeout: Timeout}}
	}
	return map[string]any{"version": 1, "hooks": hooks}
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o600)
}
