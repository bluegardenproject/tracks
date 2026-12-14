package hooks

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/gitgate"
)

func TestHintCall(t *testing.T) {
	for tool, want := range map[string]bool{
		"mcp__claude_ai_Datadog__search_datadog_logs": true,
		"mcp__figma__get_screenshot":                  true,
		"mcp__tracks__train_start":                    false,
		"Bash":                                        false,
		"":                                            false,
	} {
		if got, ok := HintCall(Payload{Tool: tool}); ok != want || (ok && got != tool) {
			t.Errorf("HintCall(%q) = %q, %v; want %v", tool, got, ok, want)
		}
	}
}

func TestHintReply(t *testing.T) {
	if got := HintReply(""); got != "" {
		t.Errorf("HintReply(\"\") = %q; want nothing", got)
	}
	var reply struct {
		Specific map[string]any `json:"hookSpecificOutput"`
		Decision string         `json:"decision"`
	}
	if err := json.Unmarshal([]byte(HintReply("Use the train.")), &reply); err != nil {
		t.Fatal(err)
	}
	if reply.Specific["hookEventName"] != "PreToolUse" || reply.Specific["additionalContext"] != "Use the train." || len(reply.Specific) != 2 {
		t.Errorf("reply = %+v; want additionalContext and no permission decision", reply.Specific)
	}
}

func TestOnlyATrackAgentGetsTheHintHook(t *testing.T) {
	const marker = "hook --train-hint --track"
	preToolUse := func(path string) string {
		var settings struct {
			Hooks map[string][]claudeMatcher `json:"hooks"`
		}
		readJSON(t, path, &settings)
		b, _ := json.Marshal(settings.Hooks["PreToolUse"])
		return string(b)
	}

	agent, _, err := InstallAgent(t.TempDir(), "claude", "t1", "", "/bin/tracks")
	if err != nil {
		t.Fatal(err)
	}
	got := preToolUse(agent)
	if !strings.Contains(got, marker) || !strings.Contains(got, `"matcher":"mcp__.*"`) || !strings.Contains(got, "AskUserQuestion|ExitPlanMode") {
		t.Errorf("a track agent's PreToolUse hooks = %s; want the hint hook beside the status one", got)
	}

	reviewer, err := Install(t.TempDir(), "claude", Command("/bin/tracks", "claude", "t1"), "")
	if err != nil {
		t.Fatal(err)
	}
	if got := preToolUse(reviewer); strings.Contains(got, marker) {
		t.Errorf("the reviewer's hooks have the hint hook: %s", got)
	}

	trainSettings, _, err := InstallTrain(t.TempDir(), "claude", "", "", "/bin/tracks",
		&MCPGate{Allow: []string{"mcp__claude_ai_Datadog"}}, nil, &gitgate.Policy{Level: gitgate.Read})
	if err != nil {
		t.Fatal(err)
	}
	if got := preToolUse(trainSettings); strings.Contains(got, marker) {
		t.Errorf("a plugin train's hooks have the hint hook: %s", got)
	}

	cursor, _, err := InstallAgent(t.TempDir(), "cursor", "t1", "", "/bin/tracks")
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	readJSON(t, cursor+"/hooks/hooks.json", &cfg)
	if b, _ := json.Marshal(cfg); strings.Contains(string(b), "train-hint") {
		t.Errorf("Cursor's hooks have the hint hook: %s", b)
	}
}
