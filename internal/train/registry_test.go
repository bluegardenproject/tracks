package train

import (
	"testing"

	"github.com/bluegardenproject/tracks/internal/plugin"
)

func TestRegistry(t *testing.T) {
	m := plugin.Manifest{
		Protocol: plugin.Version{Major: 1, Set: true},
		Name:     "datadog",
		Engines:  []string{"claude"},
		Settings: []plugin.Setting{
			{Name: "env", Type: "string", Default: ""},
			{Name: "window", Type: "string", Default: "1h"},
		},
		Components: []plugin.Component{
			{
				Kind:        plugin.Train,
				Name:        "investigate",
				Lifecycle:   "one-shot",
				Permissions: "read",
				Brief:       "briefs/investigate.md",
				RequiresMCP: []plugin.MCPRequirement{{Server: "datadog"}},
				Defaults:    &plugin.Defaults{Engine: "claude", Model: "sonnet"},
				Relay:       &plugin.Relay{Sends: []string{"report", "question"}, Reads: true},
			},
			{
				Kind:  plugin.Track,
				Name:  "triage",
				Base:  "plan",
				Brief: "briefs/triage.md",
			},
		},
	}

	kinds := KindsFromPlugin("/plugins/datadog", m)
	if len(kinds) != 1 {
		t.Fatalf("KindsFromPlugin = %d kinds, want 1", len(kinds))
	}
	reg := NewRegistry(kinds...)
	if _, ok := reg.Lookup("reviewer"); !ok {
		t.Error("registry missing built-in reviewer")
	}
	k, ok := reg.Lookup("datadog/investigate")
	if !ok {
		t.Fatal("registry missing datadog/investigate")
	}
	if k.Prefix() != "investigate" || !k.ReadsRelay() || !k.CanSend("report") || k.CanSend("event") {
		t.Errorf("unexpected kind: %+v", k)
	}
	eng, model := k.ResolveEngine("cursor")
	if eng != "claude" || model != "sonnet" {
		t.Errorf("ResolveEngine = %q, %q; want claude, sonnet", eng, model)
	}
	if got := Agent("datadog/investigate").Name(); got != "datadog/investigate" {
		t.Errorf("Agent.Name() = %q, want datadog/investigate", got)
	}
	if got := Reviewer.Name(); got != "Reviewer" {
		t.Errorf("Reviewer.Name() = %q, want Reviewer", got)
	}
}

func TestParseKindName(t *testing.T) {
	if p, c, ok := ParseKindName("datadog/investigate"); !ok || p != "datadog" || c != "investigate" {
		t.Errorf("ParseKindName(datadog/investigate) = %q, %q, %v", p, c, ok)
	}
	for _, bad := range []string{"", "reviewer", "/a", "a/", "a/b/c"} {
		if _, _, ok := ParseKindName(bad); ok {
			t.Errorf("ParseKindName(%q) unexpectedly succeeded", bad)
		}
	}
}
