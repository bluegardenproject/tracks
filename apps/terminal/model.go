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
	sideWidth                       int
	hoverX, hoverY, navScroll       int
	drag, prefix, blurred           bool
	menu                            *menu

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
			m.prefix, m.menu = false, nil
		}
	case tea.BlurMsg:
		m.blurred, m.prefix, m.drag = true, false, false
	case tea.FocusMsg:
		m.blurred = false
	case tea.KeyPressMsg:
		if m.key(msg) {
			return m, tea.Quit
		}
	case tea.PasteMsg:
		if !m.blurred && !m.small() && m.menu == nil && !m.prefix {
			m.send("paste", msg.Content)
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
	return i >= 0 && m.sessions[i].State == "running" && m.online && m.attached && !m.changing
}

func (m *model) open(id string) {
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
	m.pending = append(m.pending, protocol.Request{Op: "start", Argv: argv, Dir: m.cwd})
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
	if a.name == "quit" {
		return true
	}
	if m.changing {
		return false
	}
	m.notice = ""
	switch a.name {
	case "home":
		m.open("")
	case "open":
		if a.id != m.active && m.index(a.id) >= 0 {
			m.open(a.id)
		}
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
	case "quick":
		m.quick()
	case "stop":
		if m.active != "" && m.online {
			m.confirm()
		}
	case "confirmed":
		if a.id == m.active && m.active != "" && m.online {
			m.changing = true
			m.pending = append(m.pending, protocol.Request{Op: "stop", ID: a.id})
		}
	case "live":
		m.scroll = 0
	}
	return false
}

func (m *model) move(step int) {
	if len(m.sessions) > 0 {
		i := min(len(m.sessions)-1, max(0, m.index(m.selected)+step))
		m.selected = m.sessions[i].ID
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
}

func (m *model) quick() {
	p := &menu{Picker: widget.NewPicker("Quick Access · type to filter", nil, -1)}
	p.Filter = true
	add := func(label, detail, name, id string) {
		p.Items = append(p.Items, widget.PickerItem{Label: label, Detail: detail})
		p.actions = append(p.actions, action{name, id})
	}
	add("Grand Central", "Ctrl+B d", "home", "")
	add("New shell", "Ctrl+B n", "new", "")
	add("Toggle sidebar", "Ctrl+B s", "toggle", "")
	if m.active != "" {
		add("Stop session…", "Ctrl+B x", "stop", "")
	}
	add("Quit Terminal", "Ctrl+B z", "quit", "")
	for _, s := range m.sessions {
		add(s.ID, state(s), "open", s.ID)
	}
	m.menu = p
}

func (m *model) confirm() {
	m.menu = &menu{Picker: widget.NewPicker("Stop "+m.active+"?", []widget.PickerItem{
		{Label: "Cancel"}, {Label: "Stop and remove session"},
	}, -1), actions: []action{{name: "cancel"}, {name: "confirmed", id: m.active}}}
}

func (m *model) choose(result widget.PickerResult) bool {
	switch result {
	case widget.PickerClosed:
		m.menu = nil
	case widget.PickerChosen:
		a := m.menu.actions[m.menu.Cursor]
		m.menu = nil
		return m.act(a)
	}
	return false
}

func (m *model) menuBox() (x, y, w, h int) {
	w, h = m.menu.Size(m.width, m.height-4)
	return (m.width - w) / 2, (m.height - 4 - h) / 2, w, h
}
