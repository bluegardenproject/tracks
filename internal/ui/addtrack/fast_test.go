package addtrack

import (
	"slices"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/internal/theme"
	"github.com/bluegardenproject/tracks/internal/track"
)

// Fast Work's form has no Type and no agent to pick: it makes a Work
// track on the type's agent, and the focus never lands on what's left out.
func TestFastFormLeavesOutTypeAndAgent(t *testing.T) {
	m, _ := send(New(Config{Theme: theme.Default(), Repos: []string{"api", "web"}, Fast: true,
		RunsOn: map[track.Kind]RunsOn{track.Work: {Engine: "claude", Model: "opus"}}}), resize)
	out := m.View().Content
	if !strings.Contains(out, "Fast Work") || strings.Contains(out, "New track") {
		t.Error("the form isn't titled Fast Work")
	}
	for _, gone := range []string{"Type", "Select engine"} {
		if strings.Contains(out, gone) {
			t.Errorf("the Fast Work form shows %q", gone)
		}
	}
	for _, want := range []string{"Repos", "Name (optional)", "Prompt"} {
		if !strings.Contains(out, want) {
			t.Errorf("the Fast Work form lacks %q", want)
		}
	}
	if m.focus != ctlRepos {
		t.Errorf("focus starts on control %d, want Repos", m.focus)
	}
	want := []control{ctlRepos, ctlName, ctlTerminal, ctlPrompt, ctlCreate, ctlCancel}
	got := m.order()
	for _, c := range []control{ctlType, ctlEngine, ctlModel} {
		if slices.Contains(got, c) {
			t.Errorf("the focus order has control %d", c)
		}
	}
	if !slices.Equal(got, want) && !slices.Equal(got, slices.DeleteFunc(slices.Clone(want), func(c control) bool { return c == ctlTerminal })) {
		t.Errorf("focus order %v, want %v", got, want)
	}
	if r := m.request(); r.Kind != track.Work || r.Engine != "claude" || r.Model != "opus" {
		t.Errorf("request %+v; want a Work track on the type's agent and model", r)
	}
	// Tab goes round without stopping on the left-out fields.
	for range got {
		m, _ = send(m, tab)
		if m.focus == ctlType || m.focus == ctlEngine || m.focus == ctlModel {
			t.Fatalf("Tab landed on control %d", m.focus)
		}
	}
}
