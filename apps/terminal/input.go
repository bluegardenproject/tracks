package main

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
)

func (m *model) key(k tea.KeyPressMsg) bool {
	key := k.String()
	if m.blurred {
		return false
	}
	if m.menu != nil {
		m.menuBox()
		return m.choose(m.menu.Key(key))
	}
	if m.small() {
		if m.width >= 20 && m.height >= 4 && (key == "/" || m.prefix && (key == "q" || key == "Q")) {
			return m.act(action{name: "quick"})
		}
		m.prefix = key == "ctrl+b"
		return false
	}
	if m.settings != nil {
		m.settingsKey(key)
		return false
	}
	if m.platform != nil {
		m.platformKey(key)
		return false
	}
	if m.run != nil {
		switch key {
		case "esc":
			m.act(action{name: "back-run"})
		case "x":
			m.act(action{name: "manage-run"})
		case "d":
			m.act(action{name: "decision"})
		case "enter":
			m.act(action{name: "show-step"})
		case "up", "k":
			m.scrollRun(-1)
		case "down", "j":
			m.scrollRun(1)
		case "pgup":
			m.scrollRun(6 - m.height)
		case "pgdown":
			m.scrollRun(m.height - 6)
		}
		return false
	}
	if m.prefix {
		m.prefix = false
		switch key {
		case "ctrl+b":
			m.send("input", "\x02")
		case "q", "Q":
			return m.act(action{name: "quick"})
		case "s":
			return m.act(action{name: "toggle"})
		case "d":
			return m.act(action{name: "home"})
		case "n":
			return m.act(action{name: "new"})
		case "t":
			return m.act(action{name: "track"})
		case "w":
			return m.act(action{name: "stations"})
		case ",":
			return m.act(action{name: "settings"})
		case "x":
			return m.act(action{name: "stop"})
		case "p", "P":
			return m.act(action{name: "platform"})
		case "up", "down":
			if m.active != "" {
				if key == "up" {
					m.move(-1)
				} else {
					m.move(1)
				}
				return m.act(action{name: "open", id: m.selected})
			}
		}
		return false
	}
	if key == "ctrl+b" {
		m.prefix = true
		return false
	}
	if m.active != "" {
		switch key {
		case "shift+pgup":
			m.scrollBy(m.height - 7)
		case "shift+pgdown":
			m.scrollBy(7 - m.height)
		case "esc":
			if m.scroll > 0 {
				m.scroll = 0
			} else {
				m.send("input", "\x1b")
			}
		default:
			m.send("input", keyText(k))
		}
		return false
	}
	switch key {
	case "n":
		return m.act(action{name: "new"})
	case "t":
		return m.act(action{name: "track"})
	case "w":
		return m.act(action{name: "stations"})
	case ",":
		return m.act(action{name: "settings"})
	case "s":
		return m.act(action{name: "toggle"})
	case "/":
		return m.act(action{name: "quick"})
	case "up", "k":
		m.move(-1)
	case "down", "j":
		m.move(1)
	case "enter":
		return m.act(action{name: "open", id: m.selected})
	}
	return false
}

// Core v1 accepts terminal bytes as UTF-8 text. Use normal xterm cursor
// sequences; the supervisor handles bracketed paste separately.
func keyText(k tea.KeyPressMsg) string {
	mod := 1
	if k.Mod&tea.ModShift != 0 {
		mod++
	}
	if k.Mod&tea.ModAlt != 0 {
		mod += 2
	}
	if k.Mod&tea.ModCtrl != 0 {
		mod += 4
	}
	if seq, ok := special[k.Code]; ok {
		if mod == 1 {
			return "\x1b" + seq
		}
		body := seq[1 : len(seq)-1]
		if body == "" {
			body = "1"
		}
		return fmt.Sprintf("\x1b[%s;%d%c", body, mod, seq[len(seq)-1])
	}
	prefix := ""
	if k.Mod&tea.ModAlt != 0 {
		prefix = "\x1b"
	}
	switch k.Code {
	case tea.KeyEnter, tea.KeyKpEnter:
		return prefix + "\r"
	case tea.KeyTab:
		if k.Mod&tea.ModShift != 0 {
			return prefix + "\x1b[Z"
		}
		return prefix + "\t"
	case tea.KeyBackspace:
		if k.Mod&tea.ModCtrl != 0 {
			return prefix + "\b"
		}
		return prefix + "\x7f"
	case tea.KeyEsc:
		return prefix + "\x1b"
	}
	if k.Mod&tea.ModCtrl != 0 {
		switch {
		case k.Code == ' ':
			return prefix + "\x00"
		case k.Code >= '@' && k.Code <= '_' || k.Code >= 'a' && k.Code <= 'z':
			return prefix + string(k.Code&31)
		}
	}
	if k.Text != "" {
		return prefix + k.Text
	}
	if k.Code >= ' ' && k.Code <= '~' {
		return prefix + string(k.Code)
	}
	return ""
}

var special = map[rune]string{
	tea.KeyUp: "[A", tea.KeyDown: "[B", tea.KeyRight: "[C", tea.KeyLeft: "[D",
	tea.KeyHome: "[H", tea.KeyEnd: "[F", tea.KeyPgUp: "[5~", tea.KeyPgDown: "[6~",
	tea.KeyInsert: "[2~", tea.KeyDelete: "[3~", tea.KeyF1: "OP", tea.KeyF2: "OQ",
	tea.KeyF3: "OR", tea.KeyF4: "OS", tea.KeyF5: "[15~", tea.KeyF6: "[17~",
	tea.KeyF7: "[18~", tea.KeyF8: "[19~", tea.KeyF9: "[20~", tea.KeyF10: "[21~",
	tea.KeyF11: "[23~", tea.KeyF12: "[24~",
}

func (m *model) maxScroll() int {
	if m.screen == nil {
		return 0
	}
	_, rows := m.dimensions()
	h := strings.Count(m.screen.Screen, "\n") + 1
	if !m.screen.Alternate {
		h += len(m.screen.Scrollback)
	}
	return max(0, h-rows)
}

func (m *model) scrollBy(delta int) {
	m.scroll = min(m.maxScroll(), max(0, m.scroll+delta))
}

func (m *model) mouse(msg tea.MouseMsg) bool {
	if m.small() && m.menu == nil || m.blurred {
		return false
	}
	e := msg.Mouse()
	if m.form != nil && m.menu == nil {
		if _, ok := msg.(tea.MouseClickMsg); ok {
			m.formClick(e)
		}
		return false
	}
	step := 0
	if e.Button == tea.MouseWheelUp {
		step = -1
	}
	if e.Button == tea.MouseWheelDown {
		step = 1
	}
	if m.menu != nil {
		x, y, w, h := m.menuBox()
		switch msg.(type) {
		case tea.MouseClickMsg:
			if e.Button == tea.MouseLeft {
				if e.X < x || e.X >= x+w || e.Y < y || e.Y >= y+h {
					m.menu = nil
					return false
				}
				return m.choose(m.menu.Click(e.X-x, e.Y-y, w))
			}
		case tea.MouseWheelMsg:
			m.menu.Wheel(step)
		case tea.MouseMotionMsg:
			m.menu.Hover(e.X-x, e.Y-y, w)
		}
		return false
	}
	if m.platform != nil {
		switch msg.(type) {
		case tea.MouseClickMsg:
			if e.Button == tea.MouseLeft {
				for _, hit := range m.draw().hits {
					if e.Y == hit.y && e.X >= hit.x && e.X < hit.x+hit.w {
						return m.act(hit.action)
					}
				}
			}
		case tea.MouseMotionMsg:
			m.hoverX, m.hoverY = e.X, e.Y
		case tea.MouseWheelMsg:
			m.teamMove(3 * step)
		}
		return false
	}
	if m.settings != nil {
		switch msg.(type) {
		case tea.MouseClickMsg:
			if e.Button == tea.MouseLeft {
				page := m.draw()
				if f := m.settings.fields; f != nil && !m.changing && e.X >= 2 && e.X < m.width-2 && e.Y >= 1 && e.Y <= m.settings.fieldHeight(m.height-4) {
					m.notice = ""
					f.click(e.X-2, e.Y-1)
					return false
				}
				for _, hit := range page.hits {
					if e.Y == hit.y && e.X >= hit.x && e.X < hit.x+hit.w {
						m.settingsAction(hit.action)
						break
					}
				}
			}
		case tea.MouseMotionMsg:
			m.hoverX, m.hoverY = e.X, e.Y
		case tea.MouseWheelMsg:
			if f := m.settings.fields; f != nil && !m.changing {
				f.setFocus(f.focus + step)
			} else if m.settings.editor == nil {
				m.settings.row = min(len(m.settingsRows().Items)-1, max(0, m.settings.row+step))
			}
		}
		return false
	}
	switch msg.(type) {
	case tea.MouseWheelMsg:
		if m.run != nil {
			m.scrollRun(3 * step)
		} else if m.active != "" && e.X < m.side() {
			h := m.height - 4
			at := m.navStart(h)
			sessions, _ := m.visible()
			m.navScroll += min(max(0, len(sessions)-(h-5)), max(0, at+step)) - at
		} else if m.active == "" {
			m.move(step)
		} else {
			m.scrollBy(-3 * step)
		}
	case tea.MouseClickMsg:
		if e.Button != tea.MouseLeft {
			return false
		}
		m.prefix = false
		for _, hit := range m.draw().hits {
			if e.Y == hit.y && e.X >= hit.x && e.X < hit.x+hit.w {
				return m.act(hit.action)
			}
		}
		m.drag = m.run == nil && m.side() > 0 && e.X == m.side()-1 && e.Y >= m.headerHeight() && e.Y < m.height-4
	case tea.MouseMotionMsg:
		m.hoverX, m.hoverY = e.X, e.Y
		if m.drag {
			m.sideWidth = min(m.width-38, max(22, e.X+1))
			m.resize = true
		}
	case tea.MouseReleaseMsg:
		if m.drag {
			m.drag = false
			m.saveSidebar()
		}
	}
	return false
}
