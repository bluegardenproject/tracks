package addtrack

import (
	tea "charm.land/bubbletea/v2"
	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/theme"
	"github.com/bluegardenproject/tracks/internal/tracks"
	"github.com/bluegardenproject/tracks/internal/ui/widget"
)

// Engine is an engine added on the Engines tab, as the form offers it.
type Engine struct {
	ID, Name string
	// Default is its default model on the Engines tab, "" for its own.
	Default string
}

// RunsOn is what a type's tracks run on: the engine's ID, "" with none
// added, and the type's own model, "" for the engine's default.
type RunsOn struct{ Engine, Model string }

// modelIDLimit is how long a model id may be typed.
const modelIDLimit = 120

// followType puts the form on k's engine and model, until one is picked.
func (m Model) followType(k Kind) Model {
	if !m.chosen {
		on := m.runsOn[trackKinds[k]]
		m.engine = on.Engine
		m = m.withModel(on.Model)
	}
	return m
}

// withModel makes model the one the track runs on, in the field too.
func (m Model) withModel(model string) Model {
	m.model = model
	m.modelIn.SetValue(model)
	m.modelIn.CursorEnd()
	return m
}

func (m Model) engineInfo(id string) (Engine, bool) {
	for _, e := range m.engines {
		if e.ID == id {
			return e, true
		}
	}
	return Engine{}, false
}

func engineName(id string) string {
	if e, ok := agents.ByID(id); ok {
		return e.Name
	}
	return id
}

func (m Model) engineText() string {
	if m.engine == "" {
		return "None added"
	}
	return engineName(m.engine)
}

func (m Model) modelFallback() string {
	if e, ok := m.engineInfo(m.engine); ok && e.Default != "" {
		return "Default (" + e.Default + ")"
	}
	return "organisation default"
}

// engineProblem is why the track can't run on the engine shown, "" when
// it can.
func (m Model) engineProblem() string {
	if m.engine == "" {
		return string(tracks.ErrNoEngine)
	}
	if _, ok := m.engineInfo(m.engine); !ok {
		return engineName(m.engine) + " isn't added on the Engines tab. Add it there, or pick another agent."
	}
	return ""
}

// modelFieldWidth is the model field's width on a row width wide, the
// agent's field before it.
func (m Model) modelFieldWidth(width int) int {
	return max(8, width-min(24, max(8, width/3))-2)
}

// runsOnRow draws the agent and model fields side by side.
func (b *body) runsOnRow() {
	m := b.m
	engineW := min(24, max(8, b.width/3))
	gap := 2
	modelW := m.modelFieldWidth(b.width)
	b.hit(ctlEngine, 0, 0, engineW, 1)
	b.hit(ctlModel, 0, engineW+gap, modelW, 1)
	in := m.modelIn
	in.Placeholder = m.modelFallback()
	fg := theme.TextDefault
	if m.engine == "" {
		fg = theme.TextFaint
	}
	b.add(b.selectBox(ctlEngine, m.engineText(), fg, engineW) + "  " + widget.Input(m.palette, in, max(1, modelW-2), b.bracket(ctlModel)))
	if problem := m.engineProblem(); problem != "" {
		b.wrapped(theme.StateWarningText, problem)
	}
}

// runsOnKey handles a key on the agent field: Enter opens its picker,
// →goes on to the model, ↑/↓ leave the row.
func (m Model) runsOnKey(key string) (Model, tea.Cmd) {
	switch key {
	case "enter", "space":
		return m.openEngines(), nil
	case "right":
		return m.setFocus(ctlModel), nil
	case "up":
		return m.move(-1, false)
	case "down":
		return m.setFocus(ctlModel).move(1, false)
	}
	return m, nil
}

// modelKey handles a key on the model field, a text field: ← at its
// start goes back to the agent, ↑/↓ and Enter leave the row.
func (m Model) modelKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "left":
		if m.modelIn.Position() == 0 {
			return m.setFocus(ctlEngine), nil
		}
	case "up":
		return m.setFocus(ctlEngine).move(-1, false)
	case "down", "enter":
		return m.move(1, false)
	}
	return m.edit(msg)
}

func (m Model) openEngines() Model {
	var items []widget.PickerItem
	marked := -1
	for i, e := range m.engines {
		items = append(items, widget.PickerItem{Label: e.Name})
		if e.ID == m.engine {
			marked = i
		}
	}
	if marked < 0 && m.engine != "" {
		items = append(items, widget.PickerItem{Label: engineName(m.engine), Detail: "not added"})
		marked = len(items) - 1
	}
	if len(items) == 0 {
		m.notice = string(tracks.ErrNoEngine)
		return m
	}
	p := widget.NewPicker("Agent", items, marked)
	m.picker, m.pickerFor = &p, ctlEngine
	return m
}

// enginePicked switches to the engine picked. Another engine starts on
// its default model, or the type's own when it's the type's engine.
func (m Model) enginePicked(i int) Model {
	if i >= len(m.engines) || m.engines[i].ID == m.engine {
		return m
	}
	m.engine, m.chosen = m.engines[i].ID, true
	m = m.withModel("")
	if on := m.runsOn[trackKinds[m.kind]]; on.Engine == m.engine {
		m = m.withModel(on.Model)
	}
	return m
}
