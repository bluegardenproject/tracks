package main

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/bluegardenproject/tracks/apps/internal/preview"
	"github.com/bluegardenproject/tracks/internal/termtext"
	"github.com/bluegardenproject/tracks/internal/theme"
	"github.com/bluegardenproject/tracks/internal/ui/style"
	"github.com/bluegardenproject/tracks/internal/ui/widget"
	"github.com/bluegardenproject/tracks/packages/protocol"
	"github.com/charmbracelet/x/ansi"
)

var palette = style.New(theme.Default())

type hit struct {
	x, y, w int
	action
}

type page struct {
	lines          []string
	hits           []hit
	cursor         *tea.Cursor
	mouseX, mouseY int
}

func (p *page) hover(x, y, w int) bool {
	return p.mouseY == y && p.mouseX >= x && p.mouseX < x+w
}

func (p *page) button(x, y int, label, name string, kind widget.ButtonKind) string {
	b := widget.NewButton(label, kind)
	b.Hover = p.hover(x, y, b.Width())
	p.hits = append(p.hits, hit{x, y, b.Width(), action{name: name}})
	return b.View(palette)
}

func fg(t theme.Token, s string) string {
	return lipgloss.NewStyle().Foreground(palette.Color(t)).Render(s)
}

func pad(s string, w int) string {
	s = ansi.Truncate(s, w, "")
	return s + strings.Repeat(" ", max(0, w-lipgloss.Width(s)))
}

func (m *model) small() bool { return m.width < 36 || m.height < 10 }

const minWidthWithSidebar = 60

func (m *model) canToggleSidebar() bool {
	return m.collapsibleSidebar && m.width >= minWidthWithSidebar
}

func (m *model) side() int {
	if m.width < minWidthWithSidebar {
		return 0
	}
	if m.collapsibleSidebar && (m.sidebar == "hide" || m.sidebar != "show" && m.width < 96) {
		return 0
	}
	w := m.sideWidth
	if w == 0 {
		w = 30
	}
	return min(m.width-38, max(22, w))
}

func (m *model) headerHeight() int {
	if m.active != "" {
		return 0
	}
	if m.width >= 106 && m.height >= 26 {
		return 6
	}
	return 0
}

func (m *model) workspace() int {
	if w := m.side(); w > 0 {
		return w + 2
	}
	return 0
}

func (m *model) dimensions() (int, int) {
	return min(512, max(2, m.width-m.workspace()-4)), min(256, max(2, m.height-6))
}

func (m *model) View() tea.View {
	v := tea.NewView("")
	v.AltScreen, v.ReportFocus, v.MouseMode = true, true, tea.MouseModeAllMotion
	v.BackgroundColor = palette.Color(theme.BgBase)
	v.ForegroundColor = palette.Color(theme.TextDefault)
	if m.small() {
		if m.menu != nil {
			x, y, w, h := m.menuBox()
			v.SetContent(lipgloss.NewStyle().MarginTop(y).MarginLeft(x).Render(m.menu.View(palette, w, h)))
		} else {
			v.SetContent(widget.Cut("Need 36×10 · / Menu", m.width))
		}
		return v
	}
	p := m.draw()
	content := strings.Join(p.lines, "\n")
	if m.menu != nil {
		x, y, w, h := m.menuBox()
		content = lipgloss.NewCompositor(lipgloss.NewLayer(content),
			lipgloss.NewLayer(m.menu.View(palette, w, h)).X(x).Y(y).Z(1)).Render()
	} else if m.form != nil {
		x, y, w := m.formBox()
		content = lipgloss.NewCompositor(lipgloss.NewLayer(content),
			lipgloss.NewLayer(m.form.view(w)).X(x).Y(y).Z(1)).Render()
	} else if !m.blurred && !m.prefix {
		v.Cursor = p.cursor
	}
	v.SetContent(content)
	return v
}

func (m *model) draw() page {
	p := page{lines: make([]string, m.height), mouseX: m.hoverX, mouseY: m.hoverY}
	if m.settings != nil {
		m.drawSettings(&p)
		return p
	}
	if m.platform != nil {
		m.drawPlatform(&p)
		return p
	}
	if m.run != nil {
		m.drawRun(&p)
		return p
	}
	top, x := m.headerHeight(), m.workspace()
	if top > 0 {
		m.header(&p)
	}
	h, w := m.height-top-4, m.width-x
	var nav []string
	if x > 0 {
		nav = m.navigation(&p, top, h)
	}
	var main []string
	if m.active == "" {
		main = m.dashboard(&p, x, top, w, h)
	} else {
		main = m.terminal(&p, x, w, h)
	}
	if x == 0 && m.canToggleSidebar() {
		title := main[0]
		main[0] = ansi.Cut(title, 0, 1) + p.button(1, top, "›", "toggle", widget.ButtonAccent) +
			ansi.Cut(title, 3, w-2) + ansi.Cut(title, w-1, w)
	}
	for i, line := range main {
		if x > 0 {
			line = nav[i] + "  " + line
		}
		p.lines[top+i] = line
	}
	m.footer(&p)
	return p
}

func (m *model) header(p *page) {
	logo := []string{
		`  __________  ___   ________ _______`,
		` /_  __/ __ \/   | / ____/ //_/ ___/`,
		`  / / / /_/ / /| |/ /   / ,<  \__ \ `,
		` / / / _, _/ ___ / /___/ /| |___/ / `,
		`/_/ /_/ |_/_/  |_\____/_/ |_/____/  `,
	}
	colors := lipgloss.Blend1D(len(logo), palette.Color(theme.BannerTop), palette.Color(theme.BannerBottom))
	for i, line := range logo {
		p.lines[i] = "  " + lipgloss.NewStyle().Bold(true).Foreground(colors[i]).Render(line)
	}
}

func state(s protocol.Session) string {
	if s.ExitCode != nil {
		return fmt.Sprintf("exited (%d)", *s.ExitCode)
	}
	return s.State
}

func statusColor(s protocol.Session) theme.Token {
	if s.State == "running" {
		return theme.StateInfoText
	}
	if s.ExitCode != nil && *s.ExitCode == 0 {
		return theme.StateSuccessText
	}
	return theme.StateWarningText
}

func (m *model) navStart(h int) int {
	rows := h - 5
	sessions, index := m.visible()
	first := max(0, index-rows+1)
	return max(0, min(len(sessions)-rows, first+m.navScroll))
}

func (m *model) navigation(p *page, top, h int) []string {
	w := m.side()
	row := func(label string, active bool, y int) string {
		line := pad(widget.Cut(label, w-4), w-4)
		if active {
			return lipgloss.NewStyle().Background(palette.Color(theme.ListItemBgActive)).Foreground(palette.Color(theme.ListItemTextActive)).Bold(true).Render(line)
		}
		if p.hover(2, y, w-4) {
			return lipgloss.NewStyle().Background(palette.Color(theme.ListItemBgHover)).Foreground(palette.Color(theme.ListItemTextHover)).Render(line)
		}
		return fg(theme.TextTrackDefault, line)
	}
	body := []string{row(" ◆ Grand Central", m.active == "" && m.stationID == "", top+1), "", fg(theme.TextMuted, " Sessions")}
	p.hits = append(p.hits, hit{2, top + 1, w - 4, action{name: "home"}})
	if m.config != nil {
		name := "All Stations"
		if m.stationID != "" {
			name = m.stationTitle()
		}
		body[1] = row(" ▾ "+name, m.stationID != "" && m.active == "", top+2)
		body[2] = row("   Settings", false, top+3)
		p.hits = append(p.hits, hit{2, top + 2, w - 4, action{name: "stations"}}, hit{2, top + 3, w - 4, action{name: "settings"}})
	}
	sessions, _ := m.visible()
	start := m.navStart(h)
	for _, s := range sessions[start:] {
		if len(body) >= h-2 {
			break
		}
		p.hits = append(p.hits, hit{2, top + 1 + len(body), w - 4, action{"open", s.ID}})
		marker := "·"
		if s.State == "running" {
			marker = "●"
		}
		name, badge := " "+marker+" "+m.sessionLabel(s), ""
		if s.Decisions > 0 {
			badge = fmt.Sprintf(" ! %d", s.Decisions)
			name = pad(widget.Cut(name, w-4-len(badge)), w-4-len(badge)) + badge
		}
		body = append(body, row(name, m.root(m.active) == s.ID, top+1+len(body)))
	}
	lines := widget.BorderTitledFrame(palette, "Navigation", body, w, h, theme.BorderDefault)
	if m.canToggleSidebar() {
		lines[0] = ansi.Cut(lines[0], 0, w-6) + p.button(w-6, top, "‹", "toggle", widget.ButtonAccent) + ansi.Cut(lines[0], w-3, w)
	}
	return lines
}

func (m *model) dashboard(p *page, x, top, w, h int) []string {
	entries, index, sessions := m.entries()
	title := fmt.Sprintf("%s · %d sessions", m.stationTitle(), sessions)
	heading := "   Session"
	if n := len(entries) - sessions; n > 0 {
		title += fmt.Sprintf(" · %d run", n)
		if n > 1 {
			title += "s"
		}
		heading = "   Session / Run"
	}
	var body []string
	switch {
	case !m.online:
		body = []string{"", fg(theme.TextAccent, "Waiting for Core"), "Run tracks-core-v4 serve", fg(theme.TextMuted, widget.Cut(m.socket, w-4))}
	case len(entries) == 0:
		body = []string{"", fg(theme.TextAccent, "No sessions yet"), "Start a shell here:", fg(theme.TextMuted, widget.Cut(termtext.SingleLine(m.cwd), w-4)), "",
			"Press n or click New shell.", "Sessions keep running when you leave."}
		if m.tracks {
			body[2], body[5] = "Start a Track or shell here:", "t New Track · n New shell"
		}
	default:
		col := min(36, w-19)
		body = append(body, fg(theme.TableTextMuted, pad(heading, col)+"Status"), "")
		start := max(0, index-(h-4)+1)
		for _, s := range entries[start:] {
			if len(body) >= h-2 {
				break
			}
			y := top + 1 + len(body)
			p.hits = append(p.hits, hit{x + 2, y, w - 4, action{"open", s.id}})
			name := s.name
			label := "   " + name
			fill := lipgloss.NewStyle()
			if s.id == m.selected {
				label = " › " + name
				fill = fill.Background(palette.Color(theme.TableBgSelected))
			} else if p.hover(x+2, y, w-4) {
				fill = fill.Background(palette.Color(theme.TableBgHighlight))
			}
			line := fill.Foreground(palette.Color(theme.TableTextDefault)).Render(pad(widget.Cut(label, col-1), col)) +
				fill.Foreground(palette.Color(s.color)).Render(pad(s.status, w-4-col))
			body = append(body, line)
		}
	}
	return widget.BorderTitledFrame(palette, title, body, w, h, theme.BorderDefault)
}

func (m *model) terminal(p *page, x, w, h int) []string {
	title := "Session " + m.active
	if i := m.index(m.active); i >= 0 {
		if t := m.track(); t != nil {
			title = label(m.sessions[i]) + " · " + t.Engine
		}
		title += " · " + state(m.sessions[i])
	}
	var body []string
	if t := m.screen; t != nil {
		if m.attached {
			title += fmt.Sprintf(" · %d×%d", t.Cols, t.Rows)
		}
		rows := strings.Split(t.Screen, "\n")
		lines := rows
		if !t.Alternate {
			lines = append(append([]string(nil), t.Scrollback...), rows...)
		}
		offset := max(0, len(lines)-(h-2)-m.scroll)
		body = lines[offset:min(len(lines), offset+h-2)]
		cy := len(lines) - len(rows) + t.CursorY - offset
		if m.scroll == 0 && m.writable() && !t.CursorHidden && t.CursorX >= 0 && t.CursorX < w-4 && cy >= 0 && cy < h-2 {
			p.cursor = tea.NewCursor(x+2+t.CursorX, 1+cy)
		}
		if m.scroll > 0 {
			title += fmt.Sprintf(" · ↑ %d", m.scroll)
		}
	} else if m.attachError != "" {
		body = []string{"", fg(theme.StateWarningText, termtext.SingleLine(m.attachError))}
		if t := m.track(); t != nil {
			body = append(body, t.Branch, termtext.SingleLine(t.Dir))
		}
	} else {
		body = []string{"Attaching…"}
	}
	return widget.BorderTitledFrame(palette, title, body, w, h, theme.BorderDefault)
}

func (m *model) footer(p *page) {
	w, y := m.width, m.height-3
	location := m.stationTitle()
	if m.active != "" {
		location += " › " + m.active
		if t := m.track(); t != nil {
			location = termtext.SingleLine(t.Dir)
		}
	}
	status := fg(theme.FooterActiveText, "● Connected")
	if !m.online {
		status = fg(theme.StateWarningText, "○ Reconnecting")
	} else if m.active != "" && !m.attached {
		status = fg(theme.StateWarningText, "○ Detached")
	}
	info := m.notice
	switch {
	case !m.online && m.connection != "":
		info = m.connection
	case m.changing:
		info = "Waiting for Core…"
	case m.menu != nil:
		info = "↑↓ Choose · Enter Select · Esc Cancel"
	case m.form != nil && info == "":
		info = "Tab Next · ←→ Agent · Enter Create · Esc Cancel"
		if len(m.form.station.Repositories) > 0 {
			info = "Ctrl+R Repo · " + info
		}
	case m.attachError != "" && info == "":
		info = m.attachError
	case m.prefix:
		info = "Ctrl+B  q Quick Access · d Home · t Track · n Shell · x End"
		if m.platformAvailable() {
			info += " · p Platform"
		}
		if m.config != nil {
			info += " · w Station · , Settings"
		}
		if m.canToggleSidebar() {
			info += " · s Sidebar"
		}
	case m.scroll > 0:
		info = fmt.Sprintf("Scrollback · %d lines up", m.scroll)
	}
	left := fg(theme.FooterActiveText, location)
	if info != "" {
		left = fg(theme.TextAccentAttention, termtext.SingleLine(info))
	}
	space := w - lipgloss.Width(status) - 3
	p.lines[y] = " " + pad(widget.Cut(left, space), space) + " " + status
	line := " "
	add := func(label, name string, kind widget.ButtonKind) {
		x := lipgloss.Width(line)
		if x+lipgloss.Width(label)+2 <= w {
			line += p.button(x, y+1, label, name, kind) + " "
		}
	}
	if m.active != "" {
		add("Home", "home", widget.ButtonDefault)
		if m.platformAvailable() {
			add("Platform", "platform", widget.ButtonDefault)
		}
		if m.scroll > 0 {
			add("Live", "live", widget.ButtonAccent)
		}
	} else {
		if m.tracks {
			add("+ New Track", "track", widget.ButtonAccent)
		}
		if !m.tracks || w >= 46 {
			add("+ New shell", "new", widget.ButtonAccent)
		}
	}
	add("Quick Access", "quick", widget.ButtonDefault)
	if m.active != "" {
		add(m.stopLabel(), "stop", widget.ButtonDanger)
	}
	if m.canToggleSidebar() {
		name := "Show sidebar"
		if m.side() > 0 {
			name = "Hide sidebar"
		}
		add(name, "toggle", widget.ButtonDefault)
	}
	p.lines[y+1] = strings.TrimRight(line, " ")
	system := " Tracks v" + preview.Version + fmt.Sprintf("  ·  API %d", protocol.Version)
	if m.menu != nil || m.form != nil {
		system += "  ·  Click outside or press Esc to cancel"
	} else if m.active != "" {
		system += "  ·  Ctrl+B d Home  ·  Ctrl+B Q Quick Access"
	} else {
		system += "  ·  ↑↓ Select  ·  Enter Open  ·  Ctrl+B Q Quick Access"
	}
	p.lines[y+2] = fg(theme.FooterMuted, widget.Cut(system, w))
}
