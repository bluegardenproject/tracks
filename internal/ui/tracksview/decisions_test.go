package tracksview

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/bluegardenproject/tracks/internal/decision"
	"github.com/bluegardenproject/tracks/internal/theme"
)

func TestAnOpenDecisionShowsOnTheStationRow(t *testing.T) {
	tracks := demoTracks(2)
	tracks[0].DecisionStatus = decision.Status(2)
	m := settle(New(Config{Version: "test", Theme: theme.Default()}), tea.WindowSizeMsg{Width: 140, Height: 40}, tracksMsg{tracks: tracks})
	view := plainView(m)
	for _, line := range strings.Split(view, "\n") {
		if !strings.Contains(line, "default") {
			continue
		}
		if row1 := strings.Contains(line, "track-01"); row1 != strings.Contains(line, " 2 decisions ") {
			t.Errorf("only track-01's row should show its decisions: %q", line)
		}
	}
}
