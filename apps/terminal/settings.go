package main

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/bluegardenproject/tracks/internal/termtext"
	"github.com/bluegardenproject/tracks/internal/theme"
	"github.com/bluegardenproject/tracks/internal/ui/widget"
	"github.com/bluegardenproject/tracks/packages/protocol"
)

type settingsPage struct {
	stationID string
	tab, row  int
	editor    *settingEditor
}

type settingEditor struct {
	title string
	input textinput.Model
	req   protocol.Request
}

func (m *model) showSettings() {
	if m.config != nil && m.online {
		m.drag = false
		m.settings = &settingsPage{stationID: m.currentStation().ID}
	}
}

func agentLabel(a protocol.Agent) string {
	if a.Model == "" {
		return a.Engine + " · CLI default"
	}
	return a.Engine + " · " + a.Model
}

func (m *model) settingsRows() *menu {
	page := m.settings
	st, _ := m.config.Station(page.stationID)
	rows := new(menu)
	switch page.tab {
	case 0:
		rows.add("+ New Station", "", "create-station", "")
		for _, item := range m.config.Stations {
			name := item.Name
			if item.ID == st.ID {
				name = "◆ " + name
			}
			rows.add(name, fmt.Sprintf("%d repos · %s", len(item.Repositories), item.Agent.Engine), "manage", item.ID)
		}
	case 1:
		rows.add("+ Register repository", "", "register", "")
		for _, path := range m.config.Repositories {
			mark := "[ ] "
			if slices.Contains(st.Repositories, path) {
				mark = "[✓] "
			}
			rows.add(mark+widget.CutLeft(path, m.width-10), "", "repository", path)
		}
	case 2:
		rows.add("Global default", agentLabel(m.config.Agent), "agent", "")
		detail := agentLabel(st.Agent)
		if st.Inherited {
			detail = "Inherited · " + detail
		}
		rows.add(st.Name, detail, "agent", st.ID)
	}
	return rows
}

func (m *model) saveSetting(req protocol.Request) {
	if !m.online || m.changing {
		return
	}
	m.changing = true
	m.pending = append(m.pending, req)
}

func (m *model) settingsAction(a action) bool {
	if m.changing {
		return true
	}
	page := m.settings
	st, _ := m.config.Station(page.stationID)
	m.notice = ""
	edit := func(title, value, placeholder string, req protocol.Request) {
		in := widget.NewInput(4096, placeholder)
		in.SetValue(value)
		in.CursorEnd()
		in.Focus()
		page.editor = &settingEditor{title, in, req}
	}
	pick := func(title string) *menu {
		m.menu = &menu{Picker: widget.NewPicker(title, nil, -1)}
		return m.menu
	}
	switch a.name {
	case "back":
		m.settings = nil
	case "cancel":
		page.editor = nil
	case "save":
		m.submitSetting()
	case "station-tab", "repo-tab", "agent-tab":
		page.tab = slices.Index([]string{"station-tab", "repo-tab", "agent-tab"}, a.name)
		page.row = 0
	case "create-station":
		edit("New Station", "", "Station name", protocol.Request{Op: "create_station"})
	case "manage":
		target, ok := m.config.Station(a.id)
		if !ok {
			return true
		}
		p := pick(target.Name)
		p.add("Open Station", "", "station", target.ID)
		p.add("Configure repositories", "", "configure-repos", target.ID)
		p.add("Configure engine", "", "configure-agent", target.ID)
		if target.ID != protocol.DefaultStation {
			p.add("Rename Station", "", "rename", target.ID)
			p.add("Remove Station…", "", "remove", target.ID)
		}
	case "configure-repos", "configure-agent":
		page.stationID, page.tab, page.row = a.id, 1, 0
		if a.name == "configure-agent" {
			page.tab, page.row = 2, 1
		}
	case "rename":
		target, _ := m.config.Station(a.id)
		edit("Rename Station", target.Name, "Station name", protocol.Request{Op: "rename_station", StationID: a.id})
	case "remove":
		target, _ := m.config.Station(a.id)
		p := pick("Remove " + target.Name + "?")
		p.add("Cancel", "", "cancel", "")
		p.add("Remove empty Station", "", "remove-confirmed", a.id)
	case "remove-confirmed":
		m.saveSetting(protocol.Request{Op: "remove_station", StationID: a.id})
	case "register":
		edit("Register in "+st.Name, m.cwd, "Absolute Git path", protocol.Request{Op: "register_repository", StationID: st.ID})
	case "repository":
		p := pick(a.id)
		if slices.Contains(st.Repositories, a.id) {
			p.add("Unassign from "+st.Name, "", "unassign", a.id)
		} else {
			p.add("Assign to "+st.Name, "", "assign", a.id)
			p.add("Forget unused registration", "", "forget", a.id)
		}
	case "assign":
		m.saveSetting(protocol.Request{Op: "register_repository", StationID: st.ID, Dir: a.id})
	case "unassign":
		m.saveSetting(protocol.Request{Op: "unassign_repository", StationID: st.ID, Repository: a.id})
	case "forget":
		m.saveSetting(protocol.Request{Op: "forget_repository", Repository: a.id})
	case "agent":
		p := pick("Choose engine")
		if a.id != "" {
			p.add("Use global default", "", "inherit", a.id)
		}
		p.add("Claude", "", "claude", a.id)
		p.add("Cursor", "", "cursor", a.id)
	case "inherit":
		m.saveSetting(protocol.Request{Op: "set_agent", StationID: a.id})
	case "claude", "cursor":
		current := m.config.Agent
		if a.id != "" {
			current = st.Agent
		}
		if current.Engine != a.name {
			current.Model = ""
		}
		edit(a.name+" model", current.Model, "Empty for CLI default", protocol.Request{Op: "set_agent", StationID: a.id, Engine: a.name})
	default:
		return false
	}
	return true
}

func (m *model) submitSetting() {
	e := m.settings.editor
	req := e.req
	switch req.Op {
	case "register_repository":
		req.Dir = e.input.Value()
	case "set_agent":
		req.Model = strings.TrimSpace(e.input.Value())
	default:
		req.Name = e.input.Value()
	}
	m.saveSetting(req)
}

func (m *model) editSetting(msg tea.Msg) tea.Cmd {
	e := m.settings.editor
	if e == nil || m.blurred || m.changing {
		return nil
	}
	m.notice = ""
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch k.String() {
		case "esc":
			m.settings.editor = nil
			return nil
		case "enter":
			m.submitSetting()
			return nil
		}
	}
	var cmd tea.Cmd
	e.input, cmd = widget.UpdateInput(e.input, msg)
	return cmd
}

func (m *model) settingsKey(key string) {
	page := m.settings
	if m.changing {
		return
	}
	rows := m.settingsRows()
	page.row = min(page.row, len(rows.Items)-1)
	switch key {
	case "esc":
		m.settings = nil
		m.notice = ""
	case "left", "shift+tab":
		page.tab, page.row = (page.tab+2)%3, 0
	case "right", "tab":
		page.tab, page.row = (page.tab+1)%3, 0
	case "up":
		page.row = max(0, page.row-1)
	case "down":
		page.row = min(len(rows.Items)-1, page.row+1)
	case "enter":
		m.settingsAction(rows.actions[page.row])
	}
}

func (m *model) drawSettings(p *page) {
	page := m.settings
	st, _ := m.config.Station(page.stationID)
	w, h := m.width, m.height-4
	title := "Settings · " + st.Name
	hint := "←→ Tabs · ↑↓ Select · Enter Open · Esc Back"
	var body []string
	if e := page.editor; e != nil {
		title, hint = e.title, "Enter Save · Esc Cancel"
		e.input.SetWidth(w - 7)
		body = []string{"", widget.Input(palette, e.input, w-6, theme.BorderFocus)}
		p.lines[h+2] = " " + p.button(1, h+2, "Cancel", "cancel", widget.ButtonDefault) + "  " + p.button(11, h+2, "Save", "save", widget.ButtonAccent)
	} else {
		tabs := []string{"Stations", "Repositories", "Engines"}
		if w < 41 {
			tabs[1] = "Repos"
		}
		tabActions := []string{"station-tab", "repo-tab", "agent-tab"}
		line, x := "", 2
		for i, name := range tabs {
			kind := widget.ButtonDefault
			if i == page.tab {
				kind = widget.ButtonAccent
			}
			button := p.button(x, 1, name, tabActions[i], kind)
			line += button + " "
			x += widget.NewButton(name, kind).Width() + 1
		}
		body = []string{line, ""}
		rows := m.settingsRows()
		cursor := min(page.row, len(rows.Items)-1)
		start := max(0, cursor-(h-4)+1)
		for i := start; i < len(rows.Items) && len(body) < h-2; i++ {
			item := rows.Items[i]
			y := len(body) + 1
			p.hits = append(p.hits, hit{2, y, w - 4, rows.actions[i]})
			text := item.Label
			if item.Detail != "" {
				text += "   " + item.Detail
			}
			token, mark := theme.TextDefault, "  "
			if cursor == i || p.hover(2, y, w-4) {
				token, mark = theme.TextAccent, "› "
			}
			body = append(body, fg(token, mark+widget.Cut(termtext.SingleLine(text), w-6)))
		}
		p.lines[h+2] = " " + p.button(1, h+2, "Back", "back", widget.ButtonDefault)
	}
	copy(p.lines, widget.BorderTitledFrame(palette, title, body, w, h, theme.BorderDefault))
	if m.changing {
		hint = "Saving…"
	} else if m.notice != "" {
		hint = m.notice
	}
	p.lines[h+1] = fg(theme.TextAccentAttention, widget.Cut(termtext.SingleLine(hint), w))
	p.lines[h+3] = fg(theme.FooterMuted, widget.Cut(" Settings · "+st.Name, w))
}
