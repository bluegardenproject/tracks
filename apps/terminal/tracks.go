package main

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/bluegardenproject/tracks/internal/termtext"
	"github.com/bluegardenproject/tracks/internal/theme"
	"github.com/bluegardenproject/tracks/internal/ui/widget"
	"github.com/bluegardenproject/tracks/packages/protocol"
)

func label(s protocol.Session) string {
	if s.Track != nil {
		return termtext.SingleLine(s.Track.Name)
	}
	return s.ID
}

func (m *model) track() *protocol.Track {
	if i := m.index(m.active); i >= 0 {
		return m.sessions[i].Track
	}
	return nil
}

func (m *model) stopLabel() string {
	if m.track() != nil {
		return "End Track…"
	}
	return "Stop…"
}

type trackForm struct {
	name, repo textinput.Model
	focus      int
	cursor     bool
}

func (m *model) newTrack() {
	if !m.online || !m.tracks {
		m.notice = "Connect to a Core with Track support"
		return
	}
	f := &trackForm{name: widget.NewInput(128, "Optional"), repo: widget.NewInput(4096, "Absolute Git path")}
	f.repo.SetValue(m.cwd)
	m.form = f
	f.selectField(0)
	m.drag = false
}

func (f *trackForm) selectField(i int) {
	f.name.Blur()
	f.repo.Blur()
	f.focus = (i + 4) % 4
	switch f.focus {
	case 0:
		f.name.Focus()
	case 1:
		f.repo.Focus()
	}
}

func (m *model) submitTrack() {
	if m.changing || !m.online || !m.tracks {
		return
	}
	engine := "claude"
	if m.form.cursor {
		engine = "cursor"
	}
	m.notice, m.changing = "", true
	m.pending = append(m.pending, protocol.Request{Op: "create_track", Engine: engine,
		Name: m.form.name.Value(), Dir: m.form.repo.Value()})
}

func (m *model) formInput(msg tea.Msg) tea.Cmd {
	if m.changing || m.blurred {
		return nil
	}
	f := m.form
	m.notice = ""
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch k.String() {
		case "esc":
			m.form = nil
			return nil
		case "tab", "down":
			f.selectField(f.focus + 1)
			return nil
		case "shift+tab", "up":
			f.selectField(f.focus - 1)
			return nil
		case "enter":
			m.submitTrack()
			return nil
		case "left", "right", "space":
			if f.focus == 2 {
				f.cursor = !f.cursor
				return nil
			}
		}
	}
	var cmd tea.Cmd
	switch f.focus {
	case 0:
		f.name, cmd = widget.UpdateInput(f.name, msg)
	case 1:
		f.repo, cmd = widget.UpdateInput(f.repo, msg)
	}
	return cmd
}

func (m *model) formBox() (x, y, w int) {
	w = min(76, m.width)
	return (m.width - w) / 2, (m.height - 10) / 2, w
}

func (m *model) formClick(e tea.Mouse) {
	if m.changing || e.Button != tea.MouseLeft {
		return
	}
	x, y, w := m.formBox()
	col, row := e.X-x, e.Y-y
	switch {
	case col < 0 || col >= w || row < 0 || row >= 6:
		m.form = nil
	case row == 1 || row == 2:
		m.form.selectField(row - 1)
	case row == 3 && col >= 10 && col < 30:
		m.form.selectField(2)
		m.form.cursor = col >= 21
	case row == 4 && col >= 2 && col < 10:
		m.form = nil
	case row == 4 && col >= 12 && col < 26:
		m.submitTrack()
	}
}

func (f *trackForm) view(w int) string {
	input := func(in textinput.Model) string {
		in.SetWidth(w - 15)
		border := theme.BorderDefault
		if in.Focused() {
			border = theme.BorderFocus
		}
		return widget.Input(palette, in, w-14, border)
	}
	button := func(text string, active bool) string {
		b := widget.NewButton(text, widget.ButtonDefault)
		if active {
			b.Kind = widget.ButtonAccent
		}
		return b.View(palette)
	}
	agent := "Agent   "
	if f.focus == 2 {
		agent = fg(theme.TextAccentAttention, agent)
	}
	rows := []string{
		"Name    " + input(f.name),
		"Repo    " + input(f.repo),
		agent + button("Claude", !f.cursor) + "   " + button("Cursor", f.cursor),
		button("Cancel", false) + "  " + button("Create Track", f.focus == 3),
	}
	return strings.Join(widget.BorderTitledFrame(palette, "New Track", rows, w, 6, theme.BorderFocus), "\n")
}
