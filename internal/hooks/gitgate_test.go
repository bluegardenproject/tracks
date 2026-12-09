package hooks

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/gitgate"
)

type gitReply struct {
	Specific struct {
		Event    string          `json:"hookEventName"`
		Decision string          `json:"permissionDecision"`
		Reason   string          `json:"permissionDecisionReason"`
		Updated  json.RawMessage `json:"updatedInput"`
	} `json:"hookSpecificOutput"`
}

func bashCall(input string) Payload {
	return Payload{Event: "PreToolUse", Tool: "Bash", ToolInput: json.RawMessage(input)}
}

func decode(t *testing.T, reply string) gitReply {
	t.Helper()
	var r gitReply
	if err := json.Unmarshal([]byte(reply), &r); err != nil {
		t.Fatalf("reply %q: %v", reply, err)
	}
	if r.Specific.Event != "PreToolUse" {
		t.Errorf("reply %q isn't a PreToolUse reply", reply)
	}
	return r
}

func TestDecideGitAllowsWithTheFlagsAdded(t *testing.T) {
	pol := gitgate.Policy{Level: gitgate.Read}
	reply := decode(t, DecideGit(pol, bashCall(`{"command":"git diff origin/main...HEAD","description":"the change","timeout":5000}`)))
	if reply.Specific.Decision != "allow" {
		t.Fatalf("decision %q", reply.Specific.Decision)
	}
	// The input the call goes on with is the whole of it, command changed.
	var got map[string]any
	if err := json.Unmarshal(reply.Specific.Updated, &got); err != nil {
		t.Fatal(err)
	}
	if got["command"] != "git diff --no-ext-diff --no-textconv origin/main...HEAD" || got["description"] != "the change" || got["timeout"] != float64(5000) {
		t.Errorf("updated input %v", got)
	}

	// A command that needs no change is allowed as it is.
	reply = decode(t, DecideGit(pol, bashCall(`{"command":"git ls-files"}`)))
	if reply.Specific.Decision != "allow" || len(reply.Specific.Updated) != 0 {
		t.Errorf("unchanged command: %+v", reply.Specific)
	}
}

func TestDecideGitSendsGHThroughTheWrapper(t *testing.T) {
	pol := gitgate.Policy{Level: gitgate.PR, Repos: []string{"acme/widgets"}, GH: "/state/trains/x/bin/gh"}
	reply := decode(t, DecideGit(pol, bashCall(`{"command":"gh pr view 7 --json title","description":"d"}`)))
	var got map[string]any
	if reply.Specific.Decision != "allow" || json.Unmarshal(reply.Specific.Updated, &got) != nil {
		t.Fatalf("reply %+v", reply.Specific)
	}
	if got["command"] != "/state/trains/x/bin/gh pr view 7 --json title" || got["description"] != "d" {
		t.Errorf("updated input %v", got)
	}
	if r := decode(t, DecideGit(pol, bashCall(`{"command":"gh auth token"}`))); r.Specific.Decision != "deny" {
		t.Errorf("gh auth token: %+v", r.Specific)
	}
}

func TestDecideGitDenies(t *testing.T) {
	pol := gitgate.Policy{Level: gitgate.Read}
	tests := []struct {
		name string
		p    Payload
		says string
	}{
		{"compound", bashCall(`{"command":"git log; git push"}`), "separator"},
		{"a write", bashCall(`{"command":"git push"}`), "push is denied"},
		{"a code-running flag", bashCall(`{"command":"git diff --ext-diff"}`), "isn't on the list"},
		{"sandbox off", bashCall(`{"command":"git log","dangerouslyDisableSandbox":true}`), "outside the sandbox"},
		{"no command", bashCall(`{"description":"x"}`), "no command"},
		{"command not a string", bashCall(`{"command":["git","log"]}`), "no command"},
		{"input not an object", bashCall(`"git log"`), "can't be read"},
		{"no input", Payload{Event: "PreToolUse", Tool: "Bash"}, "can't be read"},
		{"another tool", Payload{Event: "PreToolUse", Tool: "Write", ToolInput: json.RawMessage(`{"command":"git log"}`)}, "can't be read"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reply := decode(t, DecideGit(pol, tt.p))
			if reply.Specific.Decision != "deny" || !strings.Contains(reply.Specific.Reason, tt.says) {
				t.Errorf("decision %q, reason %q; want a denial saying %q", reply.Specific.Decision, reply.Specific.Reason, tt.says)
			}
		})
	}
	// Sandbox switched off explicitly is not a use of it.
	if reply := decode(t, DecideGit(pol, bashCall(`{"command":"git log","dangerouslyDisableSandbox":false}`))); reply.Specific.Decision != "allow" {
		t.Errorf("dangerouslyDisableSandbox false: %+v", reply.Specific)
	}
}

func TestInstallTrainGitGate(t *testing.T) {
	dir := t.TempDir()
	pol := gitgate.Policy{Level: gitgate.PR, Repos: []string{"acme/widgets"}}
	settings, _, err := InstallTrain(dir, "claude", "", "", "/bin/tracks", &MCPGate{Allow: []string{"mcp__sentry"}}, nil, &pol)
	if err != nil {
		t.Fatal(err)
	}
	var st struct {
		Hooks map[string][]struct {
			Matcher string `json:"matcher"`
			Hooks   []struct {
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	readJSON(t, settings, &st)
	var bash []string
	for _, m := range st.Hooks["PreToolUse"] {
		if m.Matcher == "Bash" {
			for _, h := range m.Hooks {
				bash = append(bash, h.Command)
			}
		}
	}
	want := GitGateCommand("/bin/tracks", dir)
	if len(bash) != 1 || bash[0] != want || !strings.Contains(want, "hook --git-gate ") {
		t.Errorf("Bash hooks = %v, want [%s]", bash, want)
	}
	got, err := LoadGitPolicy(filepath.Join(dir, gitGateFile))
	if err != nil || got.Level != gitgate.PR || len(got.Repos) != 1 || got.Repos[0] != "acme/widgets" {
		t.Errorf("policy file = %+v, %v", got, err)
	}

	// Without a policy: no Bash hook and no file, as before.
	dir = t.TempDir()
	settings, _, err = InstallTrain(dir, "claude", "", "", "/bin/tracks", &MCPGate{Allow: []string{"mcp__sentry"}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b := readFile(t, settings); strings.Contains(b, "git-gate") || strings.Contains(b, `"Bash"`) {
		t.Errorf("settings without a policy = %s", b)
	}
	// Cursor has no PreToolUse hook to put it in: nothing is written.
	dir = t.TempDir()
	if _, _, err = InstallTrain(dir, "cursor", "", "", "/bin/tracks", nil, nil, &pol); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadGitPolicy(filepath.Join(dir, gitGateFile)); err == nil {
		t.Error("a policy was written for Cursor")
	}
}
