package hooks

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/bluegardenproject/tracks/internal/gitgate"
	"github.com/bluegardenproject/tracks/internal/shellx"
)

const gitGateFile = "git-gate.json"

// gitGateMatcher selects the tool calls the git gate sees: every Bash call.
const gitGateMatcher = "Bash"

// GitGateCommand is the hook command that enforces the policy in the file
// under dir that InstallTrain wrote: program is the tracks command.
func GitGateCommand(program, dir string) string {
	return shellx.Quote(program) + " hook --git-gate " + shellx.Quote(filepath.Join(dir, gitGateFile))
}

// LoadGitPolicy reads the policy file at path.
func LoadGitPolicy(path string) (gitgate.Policy, error) {
	var p gitgate.Policy
	b, err := os.ReadFile(path)
	if err != nil {
		return p, err
	}
	return p, json.Unmarshal(b, &p)
}

// DecideGit is the PreToolUse reply for a Bash call p under pol: Claude's
// JSON allowing it, with the command it should run, or denying it with a
// reason that says what to do instead. It never asks: a question in a
// hidden pane would stall the train. An input it can't read is denied.
func DecideGit(pol gitgate.Policy, p Payload) string {
	var in map[string]json.RawMessage
	if err := json.Unmarshal(p.ToolInput, &in); err != nil || p.Tool != "Bash" {
		return denyReply("this call can't be read, so it is denied: run one plain git command.")
	}
	var command string
	if err := json.Unmarshal(in["command"], &command); err != nil {
		return denyReply("this call has no command to read, so it is denied: run one plain git command.")
	}
	if b, ok := in["dangerouslyDisableSandbox"]; ok && string(b) != "false" && string(b) != "null" {
		return denyReply("Running outside the sandbox is denied for this train: run the command without dangerouslyDisableSandbox.")
	}
	v := pol.Check(command)
	if !v.Allow {
		return denyReply(v.Reason)
	}
	out := map[string]any{
		"hookEventName":            "PreToolUse",
		"permissionDecision":       "allow",
		"permissionDecisionReason": "read-only git, allowed by the train's plugin",
	}
	if v.Command != command {
		b, _ := json.Marshal(v.Command)
		in["command"] = b
		out["updatedInput"] = in
	}
	b, _ := json.Marshal(map[string]any{"hookSpecificOutput": out})
	return string(b)
}
