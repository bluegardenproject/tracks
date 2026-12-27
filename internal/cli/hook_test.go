package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bluegardenproject/tracks/internal/rpc"
)

func TestRunHook(t *testing.T) {
	tests := []struct {
		engine, input string
		reported      string // "" when nothing is reported
		reply         string
		logged        bool
	}{
		{"claude", `{"hook_event_name":"PermissionRequest"}`, "agent.waiting", "", false},
		{"claude", `{"hook_event_name":"SessionStart"}`, "", "", false},
		{"cursor", `{"hook_event_name":"beforeSubmitPrompt"}`, "agent.working turn=start", `{"continue":true}`, false},
		{"claude", `{"hook_event_name":"UserPromptSubmit"}`, "agent.working turn=start", "", false},
		{"cursor", `not json`, "", "{}", true},
		{"cursor", `{"hook_event_name":"afterAgentResponse","text":"TRACKS_PR_URL=https://github.com/a/b/pull/1"}`,
			" [https://github.com/a/b/pull/1]", "{}", false},
		{"claude", `{"hook_event_name":"Stop","last_assistant_message":"TRACKS_PR_URL=https://github.com/a/b/pull/1"}`,
			"agent.working [https://github.com/a/b/pull/1] turn=end", "", false},
	}
	for _, tt := range tests {
		var out bytes.Buffer
		var got []string
		var logs []string
		report := func(_ context.Context, p rpc.ReportParams) (rpc.ReportResult, error) {
			r := p.ID + " " + p.Event
			if len(p.PRs) > 0 {
				r += fmt.Sprint(" ", p.PRs)
			}
			if p.Turn != "" {
				r += " turn=" + p.Turn
			}
			got = append(got, r)
			return rpc.ReportResult{}, nil
		}
		logf := func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) }
		runHook(context.Background(), strings.NewReader(tt.input), &out, tt.engine, "t1", report, logf)
		want := []string(nil)
		if tt.reported != "" {
			want = []string{"t1 " + tt.reported}
		}
		if fmt.Sprint(got) != fmt.Sprint(want) || out.String() != tt.reply || (len(logs) > 0) != tt.logged {
			t.Errorf("%s %s: reported %v, replied %q, logged %v", tt.engine, tt.input, got, out.String(), logs)
		}
	}
}

func TestRunHookWithTheDaemonDown(t *testing.T) {
	var out bytes.Buffer
	var logs []string
	down := func(context.Context, rpc.ReportParams) (rpc.ReportResult, error) {
		return rpc.ReportResult{}, errors.New("connection refused")
	}
	runHook(context.Background(), strings.NewReader(`{"hook_event_name":"beforeSubmitPrompt"}`), &out, "cursor", "t1", down,
		func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) })
	if out.String() != `{"continue":true}` || len(logs) != 1 || !strings.Contains(logs[0], "connection refused") {
		t.Errorf("replied %q, logged %v; want the reply anyway and the error logged", out.String(), logs)
	}
}

func TestCursorPostToolReply(t *testing.T) {
	for _, tc := range []struct {
		event, extra string
		want         bool
	}{
		{"postToolUse", "", true},
		{"postToolUseFailure", "", true},
		{"postToolUseFailure", `,"is_interrupt":true`, false},
		{"postToolUse", `,"parent_conversation_id":"parent"`, false},
		{"postToolUse", `,"subagent_id":"child"`, false},
		{"stop", "", false},
	} {
		input := `{"hook_event_name":"` + tc.event + `","conversation_id":"chat"` + tc.extra + `}`
		var out bytes.Buffer
		report := func(_ context.Context, p rpc.ReportParams) (rpc.ReportResult, error) {
			if (p.CursorChat == "chat") != tc.want || p.Event != "agent.working" {
				t.Errorf("%s: %+v", input, p)
			}
			return rpc.ReportResult{Pointer: "relay pointer"}, nil
		}
		runHook(t.Context(), strings.NewReader(input), &out, "cursor", "a", report, t.Errorf)
		want := "{}"
		if tc.want {
			want = `{"additional_context":"relay pointer"}`
		}
		if out.String() != want {
			t.Errorf("%s: got %s, want %s", input, out.String(), want)
		}
	}
}

// A reviewer's hooks hand over its replies, and never the track's
// status: the reviewer isn't the track's agent.
func TestRunReviewerHook(t *testing.T) {
	for _, tt := range []struct {
		engine, input, replied, out string
	}{
		{"claude", `{"hook_event_name":"Stop","last_assistant_message":"Report.\nREVIEW OUTCOME: pass"}`, "t1 r1 Report.\nREVIEW OUTCOME: pass", ""},
		{"cursor", `{"hook_event_name":"afterAgentResponse","text":"An answer."}`, "t1 r1 An answer.", "{}"},
		{"claude", `{"hook_event_name":"PermissionRequest"}`, "", ""},
		{"cursor", `{"hook_event_name":"beforeSubmitPrompt"}`, "", `{"continue":true}`},
	} {
		var out bytes.Buffer
		var got string
		reply := func(_ context.Context, p rpc.ReviewReplyParams) error {
			got = p.ID + " " + p.Run + " " + p.Text
			return nil
		}
		runReviewerHook(context.Background(), strings.NewReader(tt.input), &out, tt.engine, "t1", "r1", reply, func(string, ...any) {})
		if got != tt.replied || out.String() != tt.out {
			t.Errorf("%s %s: replied %q, answered %q; want %q, %q", tt.engine, tt.input, got, out.String(), tt.replied, tt.out)
		}
	}
}

func TestReplyFileText(t *testing.T) {
	if got := replyFileText("Report.\nREVIEW OUTCOME: pass", false); got != "Report.\nREVIEW OUTCOME: pass" {
		t.Errorf("a report changed: %q", got)
	}
	if got := replyFileText("An answer.", true); got != "An answer." {
		t.Errorf("an answer changed: %q", got)
	}
	if got := replyFileText(" \n", true); strings.Contains(got, "OUTCOME") || !strings.Contains(got, "without an answer") {
		t.Errorf("a failed answer gave %q", got)
	}
	for _, failed := range []string{"", "Error: Authentication required.\n"} {
		got := replyFileText(failed, false)
		if !strings.HasSuffix(got, "REVIEW OUTCOME: not run") || !strings.Contains(got, strings.TrimSpace(failed)) {
			t.Errorf("a failed turn %q gave %q; want what it printed, and an outcome", failed, got)
		}
	}
}

func TestRunMCPGate(t *testing.T) {
	gate := filepath.Join(t.TempDir(), "mcp-gate.json")
	if err := os.WriteFile(gate, []byte(`{"allow":["mcp__claude_ai_Datadog"],"requires":["datadog"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		gate, input string
		denied      bool
	}{
		{gate, `{"hook_event_name":"PreToolUse","tool_name":"mcp__easel__chart"}`, true},
		{gate, `{"hook_event_name":"PreToolUse","tool_name":"mcp__figma__get_screenshot"}`, true},
		{gate, `{"hook_event_name":"PreToolUse","tool_name":"mcp__tracks__relay_who"}`, false},
		{gate, `{"hook_event_name":"PreToolUse","tool_name":"mcp__claude_ai_Datadog__list_datadog_skills"}`, false},
		{gate, `not json`, true},
		{filepath.Join(t.TempDir(), "gone.json"), `{"hook_event_name":"PreToolUse","tool_name":"mcp__claude_ai_Datadog__list_datadog_skills"}`, true},
		{filepath.Join(t.TempDir(), "gone.json"), `{"hook_event_name":"PreToolUse","tool_name":"mcp__tracks__relay_who"}`, false},
	}
	for _, tt := range tests {
		var out bytes.Buffer
		runMCPGate(strings.NewReader(tt.input), &out, tt.gate)
		if denied := strings.Contains(out.String(), `"permissionDecision":"deny"`); denied != tt.denied {
			t.Errorf("%s with %s: reply %q, denied = %v, want %v", tt.input, filepath.Base(tt.gate), out.String(), denied, tt.denied)
		}
	}
}

func TestRunGitGate(t *testing.T) {
	policy := filepath.Join(t.TempDir(), "git-gate.json")
	if err := os.WriteFile(policy, []byte(`{"level":"read"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(t.TempDir(), "gone.json")
	call := func(command string) string {
		b, _ := json.Marshal(map[string]any{"hook_event_name": "PreToolUse", "tool_name": "Bash", "tool_input": map[string]any{"command": command}})
		return string(b)
	}
	tests := []struct {
		policy, input string
		allowed       bool
	}{
		{policy, call("git log -3"), true},
		{policy, call("git log -3 | sh"), false},
		{policy, call("git push"), false},
		{policy, call("rm x"), false},
		{policy, `not json`, false},
		{policy, ``, false},
		{gone, call("git log -3"), false},
	}
	for _, tt := range tests {
		var out bytes.Buffer
		runGitGate(strings.NewReader(tt.input), &out, tt.policy)
		if allowed := strings.Contains(out.String(), `"permissionDecision":"allow"`); allowed != tt.allowed {
			t.Errorf("%s with %s: reply %q, allowed = %v, want %v", tt.input, filepath.Base(tt.policy), out.String(), allowed, tt.allowed)
		}
		if !strings.Contains(out.String(), `"permissionDecision"`) {
			t.Errorf("%s: reply %q decides nothing, which would leave a prompt in a hidden pane", tt.input, out.String())
		}
	}
}

func TestHoldFor(t *testing.T) {
	start := time.Now()
	holdFor(context.Background(), 50*time.Millisecond)
	if d := time.Since(start); d < 50*time.Millisecond {
		t.Errorf("waited %v, want at least 50ms", d)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start = time.Now()
	holdFor(ctx, time.Minute)
	if d := time.Since(start); d > time.Second {
		t.Errorf("a cancelled wait took %v", d)
	}
}

func TestRunTrainHint(t *testing.T) {
	tests := []struct {
		name, input, hint string
		err               error
		asked             string
		want              string
	}{
		{"a covered tool", `{"tool_name":"mcp__claude_ai_Datadog__search_datadog_logs","session_id":"s1","agent_id":"a1"}`, "Use the train.", nil,
			"t1 mcp__claude_ai_Datadog__search_datadog_logs s1 a1",
			`{"hookSpecificOutput":{"additionalContext":"Use the train.","hookEventName":"PreToolUse"}}`},
		{"no hint", `{"tool_name":"mcp__claude_ai_Slack__x","session_id":"s1"}`, "", nil, "t1 mcp__claude_ai_Slack__x s1 ", ""},
		{"Tracks' own tool", `{"tool_name":"mcp__tracks__relay_read"}`, "x", nil, "", ""},
		{"not an MCP tool", `{"tool_name":"Bash"}`, "x", nil, "", ""},
		{"unreadable input", `not json`, "x", nil, "", ""},
		{"the daemon is down", `{"tool_name":"mcp__figma__x"}`, "x", errors.New("down"), "t1 mcp__figma__x  ", ""},
	}
	for _, tt := range tests {
		var out bytes.Buffer
		asked := ""
		ask := func(_ context.Context, p rpc.TrainHintParams) (string, error) {
			asked = p.ID + " " + p.Tool + " " + p.Session + " " + p.Agent
			return tt.hint, tt.err
		}
		runTrainHint(context.Background(), strings.NewReader(tt.input), &out, "t1", ask)
		if asked != tt.asked || out.String() != tt.want {
			t.Errorf("%s: asked %q, replied %q; want %q, %q", tt.name, asked, out.String(), tt.asked, tt.want)
		}
	}
}
