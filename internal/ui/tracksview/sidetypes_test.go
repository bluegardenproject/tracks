package tracksview

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/bluegardenproject/tracks/internal/settings"
)

func TestSideTracksRowFollowsWork(t *testing.T) {
	m, types := openTypes(t)
	if view := plainView(m); !strings.Contains(view, " Side tracks ") {
		t.Fatalf("the row lacks Side tracks:\n%s", view)
	}
	m = settle(m, rightKey)
	if m.selectedKind() != settings.SideKind {
		t.Fatalf("right from Work selected %s, want the side tracks", m.selectedKind())
	}
	view := plainView(m)
	for _, want := range []string{followsWork, "Work's", "Models for side tracks", "Add a model"} {
		if !strings.Contains(view, want) {
			t.Errorf("unset side tracks lack %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "Effort") {
		t.Errorf("side tracks that follow Work show an effort:\n%s", view)
	}

	m = settle(m, downKey, enterKey)
	if view := plainView(m); !strings.Contains(view, "Side tracks: agent") || !strings.Contains(view, followsWork) {
		t.Fatalf("the agent picker should offer following Work first:\n%s", view)
	}
	m = settle(m, downKey, downKey, enterKey)
	if d := types.saved.Get(settings.SideKind); d == nil || *d != (settings.TrackType{Engine: "cursor"}) {
		t.Fatalf("saved side = %+v", d)
	}
	if m.settings.notice.text != "Side tracks run on Cursor." {
		t.Errorf("notice %q", m.settings.notice.text)
	}
	if view := plainView(m); strings.Contains(view, followsWork) || !strings.Contains(view, "Model") {
		t.Errorf("side tracks with a default of their own show their model:\n%s", view)
	}

	m = settle(m, enterKey, upKey, upKey, enterKey)
	if d := types.saved.Get(settings.SideKind); d != nil {
		t.Errorf("choosing Same as Work tracks left %+v", d)
	}
	if m.settings.notice.text != "Side tracks run like Work tracks." {
		t.Errorf("notice %q", m.settings.notice.text)
	}
}

func TestSideTracksModelsList(t *testing.T) {
	m, types := openTypes(t)
	m = settle(m, rightKey, downKey, downKey)
	if m.settings.types.focus != typeAllowed {
		t.Fatalf("focus %d after two downs on following side tracks, want the list (model and effort are hidden)", m.settings.types.focus)
	}
	m = settle(m, enterKey)
	if view := plainView(m); !strings.Contains(view, "Models for side tracks: agent") {
		t.Fatalf("Add should open the agent picker:\n%s", view)
	}
	m = settle(m, enterKey)
	if view := plainView(m); !strings.Contains(view, "Models for side tracks: Claude Code model") || !strings.Contains(view, "Sonnet (latest)") {
		t.Fatalf("the agent leads on to its models:\n%s", view)
	}
	m = settle(m, downKey, downKey, enterKey)
	if got := types.saved.SideModels; len(got) != 1 || got[0] != (settings.SideModel{Engine: "claude", Model: "sonnet"}) {
		t.Fatalf("saved list %+v, want sonnet", got)
	}
	if view := plainView(m); !strings.Contains(view, "Claude Code, sonnet") || !strings.Contains(view, "Enter removes it") {
		t.Errorf("the list shows the model, selected:\n%s", view)
	}

	m = settle(m, downKey, enterKey, enterKey, enterKey)
	if got := types.saved.SideModels; len(got) != 2 || got[1] != (settings.SideModel{Engine: "claude"}) {
		t.Fatalf("saved list %+v, want Default as a second pair", got)
	}
	if view := plainView(m); !strings.Contains(view, "Claude Code, its default model") {
		t.Errorf("a pair on the engine's default says so:\n%s", view)
	}

	m = settle(m, downKey, enterKey, enterKey, enterKey)
	if m.settings.notice.text != "Claude Code, its default model is allowed already." || len(types.saved.SideModels) != 2 {
		t.Errorf("a pair twice: notice %q, list %+v", m.settings.notice.text, types.saved.SideModels)
	}

	m = settle(m, upKey, enterKey)
	if got := types.saved.SideModels; len(got) != 1 || got[0].Model != "sonnet" {
		t.Errorf("Enter on the second pair left %+v, want sonnet alone", got)
	}
	m = settle(m, upKey, enterKey)
	if types.saved.SideModels != nil {
		t.Errorf("removing the last one left %+v, want none", types.saved.SideModels)
	}
	if view := plainView(m); strings.Contains(view, "Enter removes it") {
		t.Errorf("a removed model is still listed:\n%s", view)
	}
}

func TestSideTracksModelsListWarnsAndClicks(t *testing.T) {
	m, types := openTypes(t)
	types.saved.SideModels = []settings.SideModel{{Engine: "claude", Model: "claude-opus-4-1"}}
	m = settle(m, rightKey)
	m.settings.types.tracks = types.saved
	view := plainView(m)
	if !strings.Contains(view, "Claude Code, claude-opus-4-1") || !strings.Contains(view, notListed) {
		t.Errorf("a model the Engines tab doesn't list should say so:\n%s", view)
	}
	for y, line := range strings.Split(view, "\n") {
		if x := strings.Index(line, "Add a model"); x >= 0 {
			m = settle(m, tea.MouseClickMsg{X: len([]rune(line[:x])), Y: y, Button: tea.MouseLeft})
		}
	}
	if m.picker == nil || m.pickerFor != pickSideAgent {
		t.Fatalf("clicking Add should open the agent picker:\n%s", plainView(m))
	}
	m = settle(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	for y, line := range strings.Split(plainView(m), "\n") {
		if x := strings.Index(line, "Claude Code, claude-opus-4-1"); x >= 0 {
			m = settle(m, tea.MouseClickMsg{X: len([]rune(line[:x])), Y: y, Button: tea.MouseLeft})
		}
	}
	if types.saved.SideModels != nil {
		t.Errorf("clicking a model should remove it: %+v", types.saved.SideModels)
	}
}

func TestSideTracksModelsListIgnoresTheFrame(t *testing.T) {
	m, types := openTypes(t)
	types.saved.SideModels = []settings.SideModel{{Engine: "claude", Model: "haiku"}}
	m = settle(m, rightKey)
	m.settings.types.tracks = types.saved
	for y, line := range strings.Split(plainView(m), "\n") {
		x := strings.Index(line, "Claude Code, haiku")
		if x < 0 {
			continue
		}
		x = len([]rune(line[:x]))
		bx, by, ok := m.inSection(x, y)
		if !ok {
			t.Fatalf("the row is outside the section at %d,%d", x, y)
		}
		if row := m.allowedHit(bx, by); row != 0 {
			t.Errorf("a click on the row hit %d, want 0", row)
		}
		if row := m.allowedHit(-1, by); row != -1 {
			t.Errorf("a click left of the section hit row %d", row)
		}
	}
}

var upKey = tea.KeyPressMsg{Code: tea.KeyUp}
