package plugin

import (
	"slices"
	"strings"
	"testing"
)

func TestApprovalOf(t *testing.T) {
	m := valid()
	m.Components[0].Context = []string{"ctx/adrs"}
	a := ApprovalOf(m)
	if a.Summary() != "track custom-planner, train research" {
		t.Errorf("summary %q", a.Summary())
	}
	want := []Code{{"ctx/adrs", "custom-planner", "context provider"}, {"servers/jira", "research", "MCP server"}}
	if !slices.Equal(a.Code, want) {
		t.Errorf("code %v", a.Code)
	}
	d := a.Describe()
	for _, s := range []string{
		"track custom-planner: a track type extending plan",
		"train research: one-shot, permissions read",
		"hosts: *.atlassian.net, api.example.com:8443",
		"MCP servers shipped: servers/jira",
		"MCP servers required: datadog",
		"relay: sends report; subscribes to github.ci_failed",
		"Runs code, as you, once approved:\n  ctx/adrs (context provider of custom-planner)\n  servers/jira (MCP server of research)",
	} {
		if !strings.Contains(d, s) {
			t.Errorf("description doesn't say %q:\n%s", s, d)
		}
	}
	m.Components[1].MCP, m.Components[0].Context = nil, nil
	if d := ApprovalOf(m).Describe(); !strings.Contains(d, "Runs code: nothing") {
		t.Errorf("description:\n%s", d)
	}
}

func TestWidens(t *testing.T) {
	tests := []struct {
		name   string
		change func(*Manifest)
		want   []string
	}{
		{"same", func(*Manifest) {}, nil},
		{"narrower", func(m *Manifest) { m.Components[1].Hosts = nil }, nil},
		{"brief", func(m *Manifest) { m.Components[1].Brief = "other.md" }, nil},
		{"permissions", func(m *Manifest) { m.Components[1].Permissions = "write" }, []string{"research: permissions write, were read"}},
		{"git read", func(m *Manifest) { m.Components[1].Git = "read" }, []string{"research: git read, was none"}},
		{"git raised", func(m *Manifest) { m.Components[1].Git = "pr" }, []string{"research: git pr, was none"}},
		{"fewer permissions", func(m *Manifest) { m.Components[1].Permissions = "read" }, nil},
		{"host", func(m *Manifest) { m.Components[1].Hosts = append(m.Components[1].Hosts, "x.io") }, []string{"research: hosts x.io"}},
		{"new train", func(m *Manifest) {
			m.Components = append(m.Components, Component{Kind: Train, Name: "watcher", Lifecycle: "long-running", Permissions: "read"})
		}, []string{"new train watcher"}},
		{"base", func(m *Manifest) { m.Components[0].Base = "work" }, []string{"custom-planner: base work, was plan"}},
		{"reads", func(m *Manifest) { m.Components[1].Relay.Reads = true }, []string{"research: reads the relay"}},
		{"sends", func(m *Manifest) { m.Components[1].Relay.Sends = []string{"question", "report"} }, []string{"research: sends question"}},
		{"code", func(m *Manifest) { m.Components[1].MCP = []string{"servers/jira", "servers/gh"} }, []string{
			"research: MCP servers shipped servers/gh", "runs code: servers/gh (MCP server of research)"}},
	}
	prev := ApprovalOf(valid())
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := valid()
			tt.change(&m)
			next := ApprovalOf(m)
			if got := Widens(prev, next); !slices.Equal(got, tt.want) {
				t.Errorf("widens %q, want %q", got, tt.want)
			}
		})
	}
}

func TestApprovalMCPTools(t *testing.T) {
	limited := func(tools ...string) Manifest {
		m := valid()
		m.Components[1].RequiresMCP = []MCPRequirement{{Server: "datadog", Tools: tools}, {Server: "Mixpanel"}}
		if tools == nil {
			m.Components[1].RequiresMCP[0].Tools = nil
		}
		return m
	}
	a := ApprovalOf(limited("Run-Query", "Get-Events"))
	for _, s := range []string{"MCP servers required: Mixpanel, datadog", "datadog: only the tools Get-Events, Run-Query"} {
		if d := a.Describe(); !strings.Contains(d, s) {
			t.Errorf("description doesn't say %q:\n%s", s, d)
		}
	}
	if strings.Contains(a.Describe(), "Mixpanel: only") {
		t.Error("an unlimited server is described as limited")
	}
	if !a.Equal(ApprovalOf(limited("Get-Events", "Run-Query"))) {
		t.Error("the same tools in another order differ")
	}
	for _, other := range []Manifest{limited("Run-Query"), limited("Run-Query", "Get-Events", "Run-Other"), limited()} {
		if a.Equal(ApprovalOf(other)) {
			t.Errorf("a changed tool list is equal: %v", other.Components[1].RequiresMCP)
		}
	}
	tests := []struct {
		name       string
		prev, next Manifest
		want       []string
	}{
		{"fewer tools", limited("Run-Query", "Get-Events"), limited("Run-Query"), nil},
		{"more tools", limited("Run-Query"), limited("Run-Query", "Get-Events"), []string{"research: tools of datadog Get-Events"}},
		{"limit lifted", limited("Run-Query"), limited(), []string{"research: all tools of datadog, were only Run-Query"}},
		{"limit added", limited(), limited("Run-Query"), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Widens(ApprovalOf(tt.prev), ApprovalOf(tt.next)); !slices.Equal(got, tt.want) {
				t.Errorf("widens %q, want %q", got, tt.want)
			}
		})
	}
}

func TestApprovalEqual(t *testing.T) {
	a := ApprovalOf(valid())
	m := valid()
	m.Components[1].Hosts = []string{"api.example.com:8443", "*.atlassian.net", "*.atlassian.net"}
	if !a.Equal(ApprovalOf(m)) {
		t.Error("the same hosts in another order differ")
	}
	m.Components[1].Hosts = nil
	if a.Equal(ApprovalOf(m)) {
		t.Error("fewer hosts are equal")
	}
}

func TestDisplayNameIsNotApproved(t *testing.T) {
	m := valid()
	before := ApprovalOf(m)
	m.DisplayName = "Acme Logs"
	if !ApprovalOf(m).Equal(before) {
		t.Error("a changed display name asks for approval again")
	}
}

func TestApprovalGit(t *testing.T) {
	m := valid()
	before := ApprovalOf(m)
	if strings.Contains(before.Describe(), "git:") {
		t.Errorf("a train without git mentions it:\n%s", before.Describe())
	}
	m.Components[1].Git = "read"
	read := ApprovalOf(m)
	if read.Equal(before) {
		t.Error("granting git is not a change of what the user approved")
	}
	if !strings.Contains(read.Describe(), "git: read-only (log, diff, show, blame, grep, …)\n") {
		t.Errorf("read:\n%s", read.Describe())
	}
	m.Components[1].Git = "pr"
	pr := ApprovalOf(m)
	if !strings.Contains(pr.Describe(), "git: read-only, and pull request reads through your gh login\n") {
		t.Errorf("pr:\n%s", pr.Describe())
	}
	if got := Widens(pr, read); len(got) != 0 {
		t.Errorf("lowering git widens: %v", got)
	}
	if got := Widens(read, pr); !slices.Equal(got, []string{"research: git pr, was read"}) {
		t.Errorf("read to pr: %v", got)
	}
}
