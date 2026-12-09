package hooks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func bashPayload(command string) Payload {
	in, _ := json.Marshal(map[string]string{"command": command})
	return Payload{Event: "PreToolUse", Tool: "Bash", ToolInput: in}
}

func decision(t *testing.T, reply string) string {
	t.Helper()
	if reply == "" {
		return ""
	}
	var out struct {
		Specific struct {
			Event    string `json:"hookEventName"`
			Decision string `json:"permissionDecision"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(reply), &out); err != nil || out.Specific.Event != "PreToolUse" {
		t.Fatalf("reply %q: %v", reply, err)
	}
	return out.Specific.Decision
}

func TestDecidePushAllowsOnlyTheOwnBranch(t *testing.T) {
	const branch = "fix/side-198927-restack"
	tests := []struct {
		command string
		want    string // "" no opinion, allow, deny
	}{
		{"git push --force-with-lease", "deny"},
		{"git push --force-with-lease origin", "deny"},
		{"git push --force-with-lease --force-if-includes origin " + branch, "allow"},
		{"git push --force-with-lease --force-if-includes", "deny"},
		{"git push --force-with-lease origin HEAD", "allow"},
		{"git push --force-with-lease origin HEAD:" + branch, "allow"},
		{"git push --force-with-lease=" + branch + " origin " + branch, "allow"},
		{"git push --force-with-lease=" + branch + ":0123abc origin HEAD", "allow"},
		{"git push --force-with-lease origin main", "deny"},
		{"git push --force-with-lease origin HEAD:main", "deny"},
		{"git push --force-with-lease=main origin " + branch, "deny"},
		{"git push --force-with-lease upstream " + branch, "deny"},
		{"git push --force-with-lease origin " + branch + " other", "deny"},
		{"git push --force-with-lease --force origin " + branch, "deny"},
		{"git push --force-with-lease -f origin " + branch, "deny"},
		{"git push --force-with-lease origin +" + branch, "deny"},
		{"git push --force-with-lease --delete origin " + branch, "deny"},
		{"git push --force-with-lease --all", "deny"},
		{"git push --force-if-includes=1", "deny"},
		{"git -C ../other push --force-with-lease", "deny"},
		{"cd ../other && git push --force-with-lease", "deny"},
		{"git push --force-with-lease; rm -rf .", "deny"},
		{"git push --force-with-lease origin $(echo main)", "deny"},
		{"git push --force-with-lease origin 'main'", "deny"},
		{"git push --force-with-lease\norigin main", "deny"},
		{"git push", ""},
		{"git push origin " + branch, ""},
		{"git push --force origin main", ""},
		{"git log --oneline", ""},
		{"grep -rn force-with-lease docs", ""},
		{`git commit -m "allow git push --force-with-lease"`, ""},
		{`gh pr create --body 'run git push --force-with-lease --force-if-includes'`, ""},
		{`git commit -m 'x' && git push --force-with-lease origin other-branch`, "deny"},
		{`git push --force-with-lease origin "` + branch + `"`, "deny"},
		{"echo \\\"; git push --force-with-lease origin other-branch; echo \\\"", "deny"},
		{"git commit -m \"$(cat <<'EOF'\nuse git push --force-with-lease\nEOF\n)\"", "deny"},
		{`git commit -m "open quote git push --force-with-lease`, "deny"},
		{`echo "git push --force-with-lease"`, ""},
	}
	for _, tt := range tests {
		if got := decision(t, DecidePush(bashPayload(tt.command), branch)); got != tt.want {
			t.Errorf("%q: %q, want %q", tt.command, got, tt.want)
		}
	}
}

func TestDecidePushNeedsABranchAndABashCall(t *testing.T) {
	if got := decision(t, DecidePush(bashPayload("git push --force-with-lease"), "")); got != "deny" {
		t.Errorf("a detached worktree: %q, want deny", got)
	}
	if got := DecidePush(Payload{Tool: "Read"}, "x"); got != "" {
		t.Errorf("another tool: %q, want no opinion", got)
	}
	if got := DecidePush(Payload{Tool: "Bash"}, "x"); got != "" {
		t.Errorf("a Bash call with no command: %q, want no opinion", got)
	}
	if got := decision(t, DenyUnreadablePush()); got != "deny" {
		t.Errorf("unreadable input: %q, want deny", got)
	}
	reply := DecidePush(bashPayload("git push --force-with-lease origin main"), "feat/x")
	if !strings.Contains(reply, `\"feat/x\"`) && !strings.Contains(reply, "feat/x") {
		t.Errorf("the denial doesn't name the branch: %s", reply)
	}
}

func TestPushRulesStayNarrow(t *testing.T) {
	for _, r := range PushRules {
		if !strings.HasPrefix(r, "Bash(git push --force-") || strings.HasPrefix(r, "Bash(*") || r == "Bash(*)" {
			t.Errorf("rule %q isn't a narrow force-push rule", r)
		}
	}
}

func readSettings(t *testing.T, path string) (allow []string, preToolUse []string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Permissions struct{ Allow []string }
		Hooks       map[string][]struct {
			Matcher string
			Hooks   []struct{ Command string }
		}
	}
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	for _, m := range s.Hooks["PreToolUse"] {
		for _, h := range m.Hooks {
			preToolUse = append(preToolUse, m.Matcher+" "+h.Command)
		}
	}
	return s.Permissions.Allow, preToolUse
}

func TestInstallSideAllowsItsOwnForcePush(t *testing.T) {
	dir := t.TempDir()
	settings, _, err := InstallSide(dir, "claude", "hook-cmd", "", "/bin/tracks", []string{"/state/worktrees/t1"})
	if err != nil {
		t.Fatal(err)
	}
	allow, pre := readSettings(t, settings)
	for _, r := range PushRules {
		if !slices.Contains(allow, r) {
			t.Errorf("a side track isn't allowed %q: %q", r, allow)
		}
	}
	if !slices.Contains(pre, "Bash '/bin/tracks' hook --push-gate --within '/state/worktrees/t1'") {
		t.Errorf("no push gate on Bash: %q", pre)
	}

	plain, _, err := InstallAgent(t.TempDir(), "claude", "hook-cmd", "", "/bin/tracks")
	if err != nil {
		t.Fatal(err)
	}
	allow, pre = readSettings(t, plain)
	for _, r := range PushRules {
		if slices.Contains(allow, r) {
			t.Errorf("a main track is allowed %q", r)
		}
	}
	for _, h := range pre {
		if strings.Contains(h, "--push-gate") {
			t.Errorf("a main track has the push gate: %q", h)
		}
	}

	cursor, _, err := InstallSide(t.TempDir(), "cursor", "hook-cmd", "", "/bin/tracks", nil)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(cursor, "hooks", "hooks.json")); strings.Contains(string(b), "push-gate") {
		t.Errorf("Cursor's side track got a push gate: %s", b)
	}
}

func TestWithin(t *testing.T) {
	root := t.TempDir()
	inside := filepath.Join(root, "api")
	if err := os.Mkdir(inside, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(inside, link); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		dir     string
		folders []string
		want    bool
	}{
		{root, []string{root}, true},
		{inside, []string{root}, true},
		{filepath.Join(root, "missing", "deep"), []string{root}, true},
		{link, []string{root}, true},
		{filepath.Join(root, "..", "elsewhere"), []string{root}, false},
		{root + "-sibling", []string{root}, false},
		{t.TempDir(), []string{root}, false},
		{inside, nil, false},
		{inside, []string{""}, false},
		{"", []string{root}, false},
	} {
		if got := Within(tt.dir, tt.folders); got != tt.want {
			t.Errorf("Within(%q, %q) = %v, want %v", tt.dir, tt.folders, got, tt.want)
		}
	}
}
