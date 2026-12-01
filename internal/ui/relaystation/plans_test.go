package relaystation

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/bluegardenproject/tracks/internal/mergeplan"
	"github.com/bluegardenproject/tracks/internal/theme"
)

func TestMergePlansPanelShowsProgressAndCancels(t *testing.T) {
	now := time.Unix(1_790_000_000, 0)
	var cancelled []int64
	m := New(theme.Default(), func() time.Time { return now }).WithActions(Actions{
		CancelPlan: func(id int64) error {
			cancelled = append(cancelled, id)
			return nil
		},
	})
	m = update(m, tea.WindowSizeMsg{Width: 90, Height: 30})
	m = update(m, Loaded{
		Plans: []mergeplan.Plan{
			{
				ID:    4,
				State: mergeplan.Stopped,
				Items: []mergeplan.Item{
					{Position: 0, Repo: "acme/api", Number: 10, SHA: "1111111", State: mergeplan.ItemMerged},
					{Position: 1, Repo: "acme/api", Number: 11, SHA: "2222222", State: mergeplan.ItemStopped, Reason: "CI failed: test"},
					{Position: 2, Repo: "acme/api", Number: 12, SHA: "3333333", State: mergeplan.ItemWaiting},
				},
			},
			// Finished plans are not shown in the active plans frame.
			{ID: 3, State: mergeplan.Done},
		},
	})
	view := m.View().Content
	for _, want := range []string{"Merge plans · #4", "acme/api#10", "merged", "acme/api#11", "stopped", "CI failed: test", "acme/api#12", "waiting", "Cancel plan"} {
		if !strings.Contains(view, want) {
			t.Errorf("view missing %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "Plan #3") {
		t.Errorf("completed plan #3 should not appear in active plans panel:\n%s", view)
	}

	// Tab focuses the merge plans panel, Enter cancels plan #4.
	m = update(m, tea.KeyPressMsg{Code: tea.KeyTab})
	if !m.plans.focused {
		t.Fatal("Tab should focus the merge plans panel")
	}
	var cmd tea.Cmd
	next, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = next.(Model)
	if cmd == nil {
		t.Fatal("Enter on focused plans panel should trigger cancel cmd")
	}
	msg := cmd()
	m = update(m, msg)
	if len(cancelled) != 1 || cancelled[0] != 4 {
		t.Fatalf("cancelled = %v, want [4]", cancelled)
	}
}

func update(m Model, msg tea.Msg) Model {
	next, _ := m.Update(msg)
	return next.(Model)
}
