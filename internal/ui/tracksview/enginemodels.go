package tracksview

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/settings"
	"github.com/bluegardenproject/tracks/internal/ui/widget"
)

// openModelPicker asks for id's default model.
func (m Model) openModelPicker(id string) (Model, tea.Cmd) {
	en, ok := agents.ByID(id)
	if !ok || m.engines.settings.Get(id) == nil {
		return m, nil
	}
	return m.askModel(en, pickModel, en.Name+": default model")
}

// askModel opens the prompt for a model of en's, for purpose, filled
// with the model in use. An empty one is the organisation's default.
func (m Model) askModel(en agents.Engine, purpose int, title string) (Model, tea.Cmd) {
	current := ""
	switch purpose {
	case pickModel:
		if conf := m.engines.settings.Get(en.ID); conf != nil {
			current = conf.Model
		}
	case pickTypeModel:
		current = m.typeModel()
	case pickReviewerModel:
		current = m.reviewerModel()
	}
	note := "Empty uses the organisation's default."
	if conf := m.engines.settings.Get(en.ID); purpose != pickModel && conf != nil && conf.Model != "" {
		note = "Empty uses " + en.Name + "'s default: " + conf.Model + "."
	}
	p := widget.NewModelPrompt(title, current, note)
	m.prompt, m.promptFor, m.promptEngine = &p, purpose, en.ID
	return m, nil
}

// modelAsked acts on what the model prompt did.
func (m Model) modelAsked(r widget.PromptResult) (Model, tea.Cmd) {
	switch r {
	case widget.PromptCanceled:
		m.prompt = nil
	case widget.PromptDone:
		model, engine := m.prompt.Value(), m.promptEngine
		m.prompt = nil
		switch m.promptFor {
		case pickTypeModel:
			return m.setType(&settings.TrackType{Engine: engine, Model: model, Effort: m.carriedEffort(engine)})
		case pickReviewerModel:
			return m.setReviewer(&settings.TrackType{Engine: engine, Model: model})
		case pickSideModel:
			return m.addSideModel(settings.SideModel{Engine: engine, Model: model})
		}
		return m.editEngine(engine, func(s *settings.Engine) { s.Model = model })
	}
	return m, nil
}

// promptKey handles a key while the model prompt is open.
func (m Model) promptKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	p := *m.prompt
	m.prompt = &p
	res, cmd := p.Key(msg)
	next, doneCmd := m.modelAsked(res)
	return next, tea.Batch(cmd, doneCmd)
}

// promptPaste pastes into the model prompt.
func (m Model) promptPaste(msg tea.PasteMsg) Model {
	p := *m.prompt
	p.Paste(msg)
	m.prompt = &p
	return m
}

// promptBox is where the model prompt is drawn: centred on the window.
func (m Model) promptBox() (x, y, w, h int) {
	w, h = m.prompt.Size(m.width, m.height)
	return (m.width - w) / 2, (m.height - h) / 2, w, h
}

// promptMouse takes every mouse event while the prompt is open; a click
// outside it closes it.
func (m Model) promptMouse(msg tea.MouseClickMsg) (Model, tea.Cmd) {
	x, y, w, h := m.promptBox()
	mouse := msg.Mouse()
	if mouse.Button == tea.MouseLeft && (mouse.X < x || mouse.X >= x+w || mouse.Y < y || mouse.Y >= y+h) {
		return m.modelAsked(widget.PromptCanceled)
	}
	return m, nil
}

// withPrompt draws the open model prompt over content.
func (m Model) withPrompt(content string) string {
	if m.prompt == nil {
		return content
	}
	x, y, w, h := m.promptBox()
	box := m.prompt.View(m.palette, w, h)
	return lipgloss.NewCompositor(lipgloss.NewLayer(content), lipgloss.NewLayer(box).X(x).Y(y).Z(1)).Render()
}
