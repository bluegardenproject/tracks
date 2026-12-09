package cli

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunPushGate(t *testing.T) {
	repo := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"checkout", "-q", "-b", "feat/side-work"}} {
		if out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Skipf("git %v: %v: %s", args, err, out)
		}
	}
	bash := func(cwd, command string) string {
		in, _ := json.Marshal(map[string]any{
			"hook_event_name": "PreToolUse", "tool_name": "Bash", "cwd": cwd,
			"tool_input": map[string]string{"command": command},
		})
		return string(in)
	}
	for _, tt := range []struct {
		name, input, want string // want: "allow", "deny", or "" for no reply
	}{
		{"its own branch", bash(repo, "git push --force-with-lease --force-if-includes origin feat/side-work"), "allow"},
		{"no remote or branch named", bash(repo, "git push --force-with-lease"), "deny"},
		{"another branch", bash(repo, "git push --force-with-lease origin feat/other"), "deny"},
		{"not a force-push", bash(repo, "git push origin feat/other"), ""},
		{"only a mention", bash(repo, `git commit -m "never git push --force-with-lease origin x"`), ""},
		{"not a repo", bash(filepath.Join(repo, "nothing-here"), "git push --force-with-lease origin feat/side-work"), "deny"},
		{"outside the worktrees", bash(t.TempDir(), "git push --force-with-lease origin feat/side-work"), "deny"},
		{"no directory", bash("", "git push --force-with-lease"), "deny"},
		{"unreadable", "not json", "deny"},
	} {
		var out bytes.Buffer
		runPushGate(strings.NewReader(tt.input), &out, []string{repo})
		got := ""
		if out.Len() > 0 {
			var r struct {
				Specific struct {
					Decision string `json:"permissionDecision"`
				} `json:"hookSpecificOutput"`
			}
			if err := json.Unmarshal(out.Bytes(), &r); err != nil {
				t.Fatalf("%s: reply %q: %v", tt.name, out.String(), err)
			}
			got = r.Specific.Decision
		}
		if got != tt.want {
			t.Errorf("%s: %q, want %q (%s)", tt.name, got, tt.want, out.String())
		}
	}
}
