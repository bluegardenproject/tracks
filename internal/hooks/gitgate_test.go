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

func TestInstallTrainGHExclusion(t *testing.T) {
	excluded := func(t *testing.T, pol *gitgate.Policy, socket string) []string {
		t.Helper()
		settings, _, err := InstallTrain(t.TempDir(), "claude", "", socket, "/bin/tracks", nil, nil, pol)
		if err != nil {
			t.Fatal(err)
		}
		var st struct {
			Sandbox map[string]json.RawMessage `json:"sandbox"`
		}
		readJSON(t, settings, &st)
		if _, ok := st.Sandbox["network"]; ok != (socket != "") {
			t.Errorf("sandbox = %v, want the socket exception exactly when there is a socket", st.Sandbox)
		}
		var got []string
		if raw, ok := st.Sandbox["excludedCommands"]; ok {
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatal(err)
			}
		}
		if _, ok := st.Sandbox["allowUnsandboxedCommands"]; ok {
			t.Errorf("sandbox = %v, allowUnsandboxedCommands must stay unset", st.Sandbox)
		}
		return got
	}

	t.Run("pr excludes the wrapper with its arguments", func(t *testing.T) {
		got := excluded(t, &gitgate.Policy{Level: gitgate.PR, GH: "/state/trains/t1/bin/gh"}, "/state/daemon.sock")
		if len(got) != 1 || got[0] != "/state/trains/t1/bin/gh *" {
			t.Errorf("excludedCommands = %v, want the wrapper and ` *`", got)
		}
	})
	t.Run("the entry is the command as the gate writes it", func(t *testing.T) {
		gh := "/state/my trains/t1/bin/gh"
		got := excluded(t, &gitgate.Policy{Level: gitgate.PR, GH: gh}, "")
		cmd := (gitgate.Policy{Level: gitgate.PR, GH: gh}).Check("gh pr view 1").Command
		if len(got) != 1 || !strings.HasPrefix(cmd+" ", strings.TrimSuffix(got[0], "*")) {
			t.Errorf("excludedCommands = %v does not match the command %q", got, cmd)
		}
	})
	t.Run("read and no git exclude nothing", func(t *testing.T) {
		for name, pol := range map[string]*gitgate.Policy{
			"read":   {Level: gitgate.Read, GH: "/state/bin/gh"},
			"no git": nil,
		} {
			if got := excluded(t, pol, "/state/daemon.sock"); got != nil {
				t.Errorf("%s: excludedCommands = %v", name, got)
			}
		}
	})
	t.Run("pr without a wrapper excludes nothing", func(t *testing.T) {
		if got := excluded(t, &gitgate.Policy{Level: gitgate.PR}, ""); got != nil {
			t.Errorf("excludedCommands = %v", got)
		}
	})
}
