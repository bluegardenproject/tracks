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
	stationID  string
	tab, row   int
	editor     *settingEditor
	plugin     *protocol.Plugin
	dir        string
	gitPreview bool
	previous   *protocol.Plugin
	actions    []protocol.WorkflowAction
	launch     *protocol.WorkflowAction
	fields     *workflowFields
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
	case 3:
		m.pluginRows(rows, st)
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
		if page.plugin != nil {
			page.plugin, page.row = nil, 0
		} else {
			m.settings = nil
		}
	case "cancel":
		page.editor = nil
		if page.launch != nil {
			m.settings = nil
		}
	case "save":
		m.submitSetting()
	case "station-tab", "repo-tab", "agent-tab", "plugin-tab":
		page.tab = slices.Index(tabActions, a.name)
		page.plugin, page.row = nil, 0
	case "local-plugin":
		edit("Inspect local plugin", m.cwd, "Absolute plugin directory", protocol.Request{Op: "inspect_plugin"})
	case "git-plugin":
		edit("Inspect Git plugin", "", "HTTPS URL or absolute Git path [#ref]", protocol.Request{Op: "inspect_git_plugin"})
	case "git-update":
		p := page.plugin
		edit("Check for updates · "+p.Name, p.Git, "Git source [#ref]", protocol.Request{Op: "inspect_git_plugin", Name: p.Name, PreviousDigest: p.Digest})
	case "grant-ref":
		edit("Approve · 1Password reference only", "", "op://vault/item/field", protocol.Request{
			Op: "grant_workflow", Name: a.id, StationID: st.ID, Digest: page.plugin.Digest,
		})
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
		if m.plugins {
			p.add("Configure plugins", "", "configure-plugins", target.ID)
		}
		if target.ID != protocol.DefaultStation {
			p.add("Rename Station", "", "rename", target.ID)
			p.add("Remove Station…", "", "remove", target.ID)
		}
	case "configure-repos", "configure-agent", "configure-plugins":
		page.stationID, page.tab, page.row = a.id, 1, 0
		if a.name == "configure-agent" {
			page.tab, page.row = 2, 1
		} else if a.name == "configure-plugins" {
			page.tab = 3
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
		return m.pluginAction(a, st)
	}
	return true
}

func (m *model) submitSetting() {
	e := m.settings.editor
	req := e.req
	switch req.Op {
	case "start_workflow":
		values, err := m.settings.fields.values()
		if err != nil {
			m.notice = err.Error()
			return
		}
		req.Inputs = values
	case "grant_workflow":
		req.CredentialRef = strings.TrimSpace(e.input.Value())
		if !strings.HasPrefix(req.CredentialRef, "op://") {
			m.notice = "Use an op:// reference, never a token"
			return
		}
	case "register_repository", "inspect_plugin":
		req.Dir = e.input.Value()
	case "inspect_git_plugin":
		req.Git = e.input.Value()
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
			m.settingsAction(action{name: "cancel"})
			return nil
		case "enter":
			m.submitSetting()
			return nil
		}
	}
	if m.settings.fields != nil {
		return m.settings.fields.update(msg)
	}
	var cmd tea.Cmd
	e.input, cmd = widget.UpdateInput(e.input, msg)
	return cmd
}

var tabActions = []string{"station-tab", "repo-tab", "agent-tab", "plugin-tab"}

func (m *model) tabs() []string {
	if m.plugins {
		if m.width < 44 {
			return []string{"Stn", "Repo", "Agent", "Plugins"}
		}
		if m.width < 50 {
			return []string{"Stations", "Repos", "Engines", "Plugins"}
		}
		return []string{"Stations", "Repositories", "Engines", "Plugins"}
	}
	if m.width < 41 {
		return []string{"Stations", "Repos", "Engines"}
	}
	return []string{"Stations", "Repositories", "Engines"}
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
		m.settingsAction(action{name: "back"})
	case "left", "shift+tab", "right", "tab":
		n, delta := len(m.tabs()), 1
		if key == "left" || key == "shift+tab" {
			delta = n - 1
		}
		m.settingsAction(action{name: tabActions[(page.tab+delta)%n]})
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
		label := "Save"
		if e.req.Op == "inspect_plugin" || e.req.Op == "inspect_git_plugin" {
			label = "Inspect"
		} else if e.req.Op == "grant_workflow" {
			label = "Approve"
		} else if page.launch != nil {
			label = "Run"
		}
		title, hint = e.title, "Enter "+label+" · Esc Cancel"
		if a := page.launch; a != nil {
			hint = "Tab Next · ←→ Choose · Enter Run · Esc Cancel"
			body = page.fields.view(w-4, page.fieldHeight(h))
			if h >= 8 {
				body = append(body, widget.Cut(a.Access, w-4), widget.Cut(a.ID+" · "+a.Provider+" · "+agentLabel(st.Agent), w-4))
			}
		} else {
			e.input.SetWidth(w - 7)
			body = []string{"", widget.Input(palette, e.input, w-6, theme.BorderFocus)}
		}
		p.lines[h+2] = " " + p.button(1, h+2, "Cancel", "cancel", widget.ButtonDefault) + "  " + p.button(11, h+2, label, "save", widget.ButtonAccent)
	} else {
		line, x := "", 2
		for i, name := range m.tabs() {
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
		hint = "Waiting for Core…"
	} else if m.notice != "" {
		hint = m.notice
	}
	p.lines[h+1] = fg(theme.TextAccentAttention, widget.Cut(termtext.SingleLine(hint), w))
	p.lines[h+3] = fg(theme.FooterMuted, widget.Cut(" Settings · "+st.Name, w))
	if page.launch != nil {
		p.lines[h+3] = fg(theme.FooterMuted, widget.Cut(" Workflow · "+st.Name, w))
	}
}

func (page *settingsPage) fieldHeight(h int) int {
	if h < 8 {
		return h - 2
	}
	return h - 4
}
