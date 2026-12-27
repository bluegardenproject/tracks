package main

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/bluegardenproject/tracks/internal/ui/widget"
	"github.com/bluegardenproject/tracks/packages/protocol"
)

type model struct {
	socket, cwd, shell, preferences string
	launch                          []string
	width, height                   int
	sidebar                         string
	collapsibleSidebar              bool
	sideWidth                       int
	hoverX, hoverY, navScroll       int
	drag, prefix, blurred           bool
	menu                            *menu
	form                            *trackForm
	tracks, plugins, gitPlugins     bool
	workflows                       bool
	runs                            []protocol.Run
	run                             *protocol.Run
	runStep                         string
	decisions, teams                bool
	platform                        *platform
	config                          *protocol.Settings
	stationID                       string
	settings                        *settingsPage
	refreshing                      bool

	sessions                        []protocol.Session
	active, selected                string
	screen                          *protocol.Terminal
	scroll                          int
	attached, resize                bool
	notice, connection, attachError string

	online, busy, changing bool
	pending                []protocol.Request
	retry, listAt, frameAt time.Time
}

func (m *model) Init() tea.Cmd {
	return tea.Batch(clock(), m.next(time.Now()))
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tick:
		cmd = clock()
	case result:
		m.receive(msg, time.Now())
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.resize = true
		m.drag = false
		if m.small() {
			m.prefix, m.menu, m.form = false, nil, nil
			m.settings, m.platform = nil, nil
		}
	case tea.BlurMsg:
		m.blurred, m.prefix, m.drag = true, false, false
	case tea.FocusMsg:
		m.blurred = false
	case tea.KeyPressMsg:
		if m.menu == nil && m.settings != nil && m.settings.editor != nil {
			cmd = m.editSetting(msg)
		} else if m.menu == nil && m.form != nil {
			cmd = m.formInput(msg)
		} else if m.key(msg) {
			return m, tea.Quit
		}
	case tea.PasteMsg, tea.ClipboardMsg:
		if m.blurred || m.small() || m.menu != nil || m.prefix || m.platform != nil {
			break
		}
		if m.settings != nil {
			cmd = m.editSetting(msg)
		} else if m.form != nil {
			cmd = m.formInput(msg)
		} else if paste, ok := msg.(tea.PasteMsg); ok {
			m.send("paste", paste.Content)
		}
	case tea.MouseMsg:
		if m.mouse(msg) {
			return m, tea.Quit
		}
	}
	return m, tea.Batch(cmd, m.next(time.Now()))
}

func (m *model) index(id string) int {
	return slices.IndexFunc(m.sessions, func(s protocol.Session) bool { return s.ID == id })
}

func (m *model) writable() bool {
	i := m.index(m.active)
	return i >= 0 && m.sessions[i].State == "running" && m.online && m.attached && !m.changing && m.platform == nil
}

func (m *model) open(id string) {
	m.settings, m.platform = nil, nil
	m.run = nil
	m.runStep = ""
	m.active, m.screen, m.scroll = id, nil, 0
	m.navScroll = 0
	m.attached, m.resize = false, true
	m.attachError, m.menu, m.prefix = "", nil, false
	m.frameAt = time.Time{}
	if id != "" {
		m.selected = id
	}
}

func (m *model) start(argv []string) {
	m.changing = true
	m.pending = append(m.pending, protocol.Request{Op: "start", Argv: argv, Dir: m.cwd, StationID: m.currentStation().ID})
}

func (m *model) send(op, text string) {
	if text == "" || !m.writable() {
		return
	}
	m.scroll = 0
	if n := len(m.pending); n > 0 {
		last := &m.pending[n-1]
		if op == "input" && last.Op == op && last.ID == m.active && len(last.Text)+len(text) < 8192 {
			last.Text += text
			return
		}
	}
	m.pending = append(m.pending, protocol.Request{Op: op, ID: m.active, Text: text})
}

type action struct {
	name, id string
}

func (m *model) act(a action) bool {
	m.prefix = false
	switch a.name {
	case "quick":
		m.quick()
		return false
	case "quit":
		m.menu = &menu{Picker: widget.NewPicker("Quit Terminal?", []widget.PickerItem{
			{Label: "Cancel"}, {Label: "Quit", Detail: "Sessions keep running"},
		}, -1), actions: []action{{name: "cancel"}, {name: "quit-confirmed"}}}
		return false
	case "quit-confirmed":
		return true
	}
	if m.changing || a.name == "toggle" && !m.canToggleSidebar() {
		return false
	}
	m.notice = ""
	switch a.name {
	case "track", "new", "settings", "stations", "workflow":
		m.platform = nil
	}
	if a.name == "platform" || strings.HasPrefix(a.name, "team-") {
		m.platformAct(a)
		return false
	}
	switch a.name {
	case "home":
		m.selectStation("")
	case "workflow":
		m.workflowForm(a.id)
	case "run", "back-run", "manage-run", "cancel_run", "forget_run", "decision", "show-step", "step", "approve", "reject":
		m.runAction(a)
	case "open":
		if a.id != m.active && m.index(a.id) >= 0 {
			m.open(a.id)
		} else if m.active == "" && a.id != "" {
			m.runAction(action{"run", a.id})
		}
	case "track":
		m.newTrack()
	case "pick-repo":
		if m.form != nil {
			m.form.setRepo(a.id)
		}
	case "stations":
		m.pickStation()
	case "station":
		m.selectStation(a.id)
	case "settings":
		m.showSettings()
	case "new":
		if m.online {
			m.start([]string{m.shell})
		} else {
			m.notice = "Start tracks-core-v4 serve first"
		}
	case "toggle":
		if m.side() > 0 {
			m.sidebar = "hide"
		} else {
			m.sidebar = "show"
		}
		m.saveSidebar()
		m.resize = true
	case "stop":
		if m.active != "" && m.online {
			m.confirm()
		}
	case "confirmed":
		if i := m.index(a.id); i >= 0 && m.online {
			op := "stop"
			if s := m.sessions[i]; s.Track != nil || s.Main != "" {
				op = "end_track"
			}
			m.changing = true
			m.pending = append(m.pending, protocol.Request{Op: op, ID: a.id})
		}
	case "live":
		m.scroll = 0
	}
	return false
}

func (m *model) move(step int) {
	if m.run != nil {
		return
	}
	entries, index, _ := m.entries()
	m.selected = ""
	if len(entries) != 0 {
		m.selected = entries[min(len(entries)-1, max(0, index+step))].id
	}
}

func (m *model) readSidebar() {
	b, err := os.ReadFile(m.preferences)
	if err != nil {
		return
	}
	mode, width, _ := strings.Cut(string(b), " ")
	if mode == "" || mode == "show" || mode == "hide" {
		m.sidebar = mode
		m.sideWidth, _ = strconv.Atoi(width)
	}
}

func (m *model) saveSidebar() {
	if m.preferences == "" {
		return
	}
	err := os.MkdirAll(filepath.Dir(m.preferences), 0700)
	if err == nil {
		err = os.WriteFile(m.preferences, []byte(m.sidebar+" "+strconv.Itoa(m.sideWidth)), 0600)
	}
	if err != nil {
		m.notice = "Cannot save sidebar preference: " + err.Error()
	}
}

type menu struct {
	widget.Picker
	actions []action
	// outdated reports that what a Platform menu asks about has changed.
	outdated func(*platform) bool
}

func (m *model) quick() {
	p := &menu{Picker: widget.NewPicker("Quick Access · type to filter", nil, -1)}
	p.Filter = true
	add := p.add
	if m.small() || m.changing {
		p.Title = "Quick Access"
		add("Quit…", "", "quit", "")
		m.menu = p
		return
	}
	add("Grand Central", "Ctrl+B d", "home", "")
	if m.tracks {
		add("New Track", "Ctrl+B t", "track", "")
	}
	add("New shell", "Ctrl+B n", "new", "")
	if m.platform == nil && m.platformAvailable() {
		add("Platform", "Ctrl+B p", "platform", "")
	}
	if st := m.currentStation(); m.workflows {
		for _, a := range st.Actions {
			if st.Agent.Engine == a.Engine {
				add(a.Title, a.ID+" · "+st.Name, "workflow", a.Grant)
			}
		}
	}
	if m.config != nil {
		add("Switch Station", "Ctrl+B w", "stations", "")
		add("Settings", "Ctrl+B ,", "settings", "")
	}
	if m.canToggleSidebar() {
		add("Toggle sidebar", "Ctrl+B s", "toggle", "")
	}
	if m.active != "" {
		add(m.stopLabel(), "Ctrl+B x", "stop", "")
	}
	add("Quit Terminal…", "", "quit", "")
	m.menu = p
}

func (m *model) confirm() { m.confirmEnd(m.active) }

func (m *model) confirmEnd(id string) {
	i := m.index(id)
	if i < 0 {
		m.notice = "No live session to end"
		return
	}
	s := m.sessions[i]
	if slices.ContainsFunc(m.sessions, func(c protocol.Session) bool { return c.Main == id }) {
		m.notice = "End its participants first, from Platform"
		return
	}
	title, choice := "Stop "+id+"?", "Stop and remove session"
	switch {
	case s.Track != nil:
		title, choice = "End "+label(s)+"?", "Stop agent and remove clean worktree"
	case s.Main != "":
		title, choice = "End "+label(s)+"?", "Stop and remove participant"
	}
	m.menu = &menu{Picker: widget.NewPicker(title, []widget.PickerItem{
		{Label: "Cancel"}, {Label: choice},
	}, -1), actions: []action{{name: "cancel"}, {name: "confirmed", id: id}}}
}

func (m *model) choose(result widget.PickerResult) bool {
	switch result {
	case widget.PickerClosed:
		m.menu = nil
	case widget.PickerChosen:
		a := m.menu.actions[m.menu.Cursor]
		m.menu = nil
		if m.settings != nil && m.settingsAction(a) {
			return false
		}
		return m.act(a)
	}
	return false
}

func (m *model) menuBox() (x, y, w, h int) {
	height := m.height - 4
	if m.small() {
		height = m.height
	}
	w, h = m.menu.Size(m.width, height)
	return (m.width - w) / 2, (height - h) / 2, w, h
}
