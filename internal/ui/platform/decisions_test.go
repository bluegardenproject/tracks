package platform

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/bluegardenproject/tracks/internal/theme"
)

func TestDecisionsComeFirstUnderSignals(t *testing.T) {
	opened := 0
	c := Config{Theme: theme.Default(), OpenRelayStation: func() error { opened++; return nil }}
	m := update(t, New(c), size, loadedMsg{signals: Signals{
		Decisions: []Decision{{Number: 3, Question: "Merge #283 first, then the rest?"}},
		RelayNew:  2, PRs: []PR{{PR: "PR #12", Action: "solve 1 comment"}},
	}})
	out := view(m)
	decide, station, pr := rowOf(t, m, "Decide #3"), rowOf(t, m, "Relay Station"), rowOf(t, m, "PR #12")
	if !(decide < station && station < pr) {
		t.Errorf("want the decision, then the Relay Station, then the PR:\n%s", out)
	}
	if !strings.Contains(out, "Merge") {
		t.Errorf("the question should show, cut to the pane:\n%s", out)
	}
	_, cmd := m.Update(tea.MouseClickMsg{X: 4, Y: decide, Button: tea.MouseLeft})
	if cmd == nil {
		t.Fatal("a click on the decision did nothing")
	}
	update(t, m, cmd())
	if opened != 1 {
		t.Errorf("a click on the decision opened the Relay Station %d times, want once", opened)
	}
}
