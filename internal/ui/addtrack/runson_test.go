package addtrack

import (
	"context"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/bluegardenproject/tracks/internal/theme"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/tracks"
	"github.com/bluegardenproject/tracks/internal/ui/widget"
)

var cursorAgent = Engine{ID: "cursor", Name: "Cursor"}

// withCursor is a form with Claude Code and Cursor added.
func withCursor() Model {
	m, _ := send(New(Config{
		Theme: theme.Default(), Repos: []string{"tracks"},
		RunsOn:  map[track.Kind]RunsOn{track.Work: {Engine: "claude", Model: "opus"}, track.Ask: {Engine: "cursor", Model: "gpt-5"}},
		Engines: []Engine{claudeCode, cursorAgent},
	}), resize)
	return m
}

func labels(p *widget.Picker) []string {
	var out []string
	for _, it := range p.Items {
		out = append(out, it.Label+" "+it.Detail)
	}
	return out
}

// choose opens c's picker and picks the item labelled label.
func choose(t *testing.T, m Model, c control, label string) Model {
	t.Helper()
	m = m.setFocus(c)
	m, _ = send(m, enter)
	if m.picker == nil {
		t.Fatalf("no picker for %d", c)
	}
	for i, it := range m.picker.Items {
		if it.Label == label {
			m, _ = m.pickerDone(pick(m.picker, i))
			return m
		}
	}
	t.Fatalf("%q isn't offered: %q", label, labels(m.picker))
	return m
}

func pick(p *widget.Picker, i int) widget.PickerResult {
	p.Cursor = i
	return widget.PickerChosen
}

func TestTypingTheModel(t *testing.T) {
	m := ready(t, nil).setFocus(ctlModel)
	if m.modelIn.Value() != "opus" || !m.modelIn.Focused() {
		t.Fatalf("the field should start on the type's model, focused: %q", m.modelIn.Value())
	}
	for range len("opus") {
		m, _ = send(m, tea.KeyPressMsg{Code: tea.KeyBackspace})
	}
	if m.model != "" || m.modelFallback() != "Default (sonnet)" {
		t.Errorf("an emptied field: model %q, falls back to %q", m.model, m.modelFallback())
	}
	m, _ = send(m, tea.PasteMsg{Content: "gemini-4-neon[context=300k]"})
	if m.model != "gemini-4-neon[context=300k]" || m.request().Model != m.model || m.request().Engine != "claude" {
		t.Errorf("typed %q, requests %q on %q", m.model, m.request().Model, m.request().Engine)
	}
	if m = m.setKind(Ask); m.engine != "claude" || m.model != "gemini-4-neon[context=300k]" {
		t.Errorf("another type dropped the typed model: %s %q", m.engine, m.model)
	}
	if !m.dirty() {
		t.Error("a typed model isn't something Esc would lose")
	}
}

func TestTheModelFollowsTheTypeUntilTyped(t *testing.T) {
	m := withCursor()
	if m.model != "opus" || m.modelIn.Value() != "opus" {
		t.Fatalf("a Work form starts on the type's model: %q, field %q", m.model, m.modelIn.Value())
	}
	if m = m.setKind(Ask); m.engine != "cursor" || m.model != "gpt-5" || m.modelIn.Value() != "gpt-5" {
		t.Errorf("an untouched form follows Ask's: %s %q, field %q", m.engine, m.model, m.modelIn.Value())
	}
}

func TestPickingTheAgent(t *testing.T) {
	m := withCursor()
	m = choose(t, m, ctlEngine, "Cursor")
	if m.engine != "cursor" || m.model != "" {
		t.Errorf("another agent should start on Default: %s %q", m.engine, m.model)
	}
	m = choose(t, m, ctlEngine, "Claude Code")
	if m.engine != "claude" || m.model != "opus" {
		t.Errorf("back on the type's agent should be the type's model: %s %q", m.engine, m.model)
	}
	if r := m.request(); r.Engine != "claude" || r.Model != "opus" {
		t.Errorf("request runs on %s %q", r.Engine, r.Model)
	}
}

func TestAnAgentThatIsNotAddedCantCreate(t *testing.T) {
	created := false
	m := ready(t, func(context.Context, tracks.Request, func(string)) (Created, error) {
		created = true
		return Created{}, nil
	}).setKind(Ask)
	m = m.setFocus(ctlCreate)
	m, cmd := send(m, enter)
	if cmd != nil || m.creating != nil || created || m.focus != ctlEngine || m.notice != m.engineProblem() {
		t.Errorf("created %v, focus %d, notice %q", m.creating != nil, m.focus, m.notice)
	}
	m = m.setFocus(ctlEngine)
	m, _ = send(m, enter)
	if got := labels(m.picker); len(got) != 2 || got[1] != "Cursor not added" {
		t.Errorf("agents %q", got)
	}
}

func TestTheEngineFollowsTheName(t *testing.T) {
	for k := range kinds {
		order := controls(Kind(k))
		i := slices.Index(order, ctlName)
		if i < 0 || i+2 >= len(order) || order[i+1] != ctlEngine || order[i+2] != ctlModel {
			t.Errorf("%s: focus order %v, want the engine right after the name", kinds[k].label, order)
		}
	}
	lines, _ := ready(t, nil).body(80)
	view := escapes.ReplaceAllString(strings.Join(lines, "\n"), "")
	name, engine := strings.Index(view, "Name (optional)"), strings.Index(view, "Select engine")
	if name < 0 || engine < name || strings.Index(view, "Terminal") < engine {
		t.Errorf("Select engine should sit between Name and Terminal:\n%s", view)
	}
}

func TestTheRunsOnRowIsOneStop(t *testing.T) {
	m := ready(t, nil).setFocus(ctlEngine)
	for _, step := range []struct {
		key  tea.KeyPressMsg
		want control
	}{
		{tea.KeyPressMsg{Code: tea.KeyRight}, ctlModel},
		{tea.KeyPressMsg{Code: tea.KeyUp}, ctlName},
		{tea.KeyPressMsg{Code: tea.KeyTab}, ctlEngine},
		{tea.KeyPressMsg{Code: tea.KeyTab}, ctlModel},
		{tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}, ctlEngine},
		{tea.KeyPressMsg{Code: tea.KeyDown}, ctlTerminal},
	} {
		if m, _ = send(m, step.key); m.focus != step.want {
			t.Fatalf("%s moved to %d, want %d", step.key, m.focus, step.want)
		}
	}
}
