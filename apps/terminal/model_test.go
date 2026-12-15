package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/cvt"
	"charm.land/lipgloss/v2"
	"github.com/bluegardenproject/tracks/packages/protocol"
	"github.com/charmbracelet/x/ansi"
)

func attached() *model {
	s := protocol.Session{ID: "QX75SYB47L2476MYCQQA", State: "running"}
	return &model{width: 128, height: 38, online: true, attached: true,
		sessions: []protocol.Session{s}, active: s.ID, selected: s.ID,
		screen: &protocol.Terminal{Cols: 92, Rows: 32, Screen: "界🙂\nsecond", CursorX: 4, CursorY: 0}}
}

func TestLayout(t *testing.T) {
	for _, sz := range [][2]int{{128, 38}, {106, 26}, {96, 24}, {80, 24}, {60, 17}, {36, 10}, {20, 6}, {0, 0}} {
		t.Run(fmt.Sprint(sz), func(t *testing.T) {
			m := attached()
			m.width, m.height = sz[0], sz[1]
			for i := range 40 {
				m.sessions = append(m.sessions, protocol.Session{ID: fmt.Sprintf("S-%d", i), State: "running"})
			}
			check := func() {
				t.Helper()
				view := m.View()
				if m.width == 0 && view.Content == "" {
					return
				}
				lines := strings.Split(view.Content, "\n")
				if len(lines) > m.height {
					t.Fatalf("%d rows in %d", len(lines), m.height)
				}
				for _, line := range lines {
					if w := lipgloss.Width(line); w > m.width {
						t.Fatalf("%d cols: %q", w, ansi.Strip(line))
					}
				}
			}
			check()
			m.quick()
			check()
			m.open("")
			m.move(100)
			check()
			if m.small() {
				return
			}
			raw := ansi.Strip(m.View().Content)
			if !strings.Contains(raw, "S-39") || !strings.Contains(raw, "Grand Central") {
				t.Fatal(raw)
			}
			if strings.Contains(raw, "__________") != (m.headerHeight() == 6) {
				t.Fatal("banner visibility")
			}
			p := m.draw()
			if p.lines[m.height-4] != "" {
				t.Fatal("reserved footer row used")
			}
			for _, b := range p.hits {
				label := strings.TrimSpace(ansi.Strip(ansi.Cut(p.lines[b.y], b.x, b.x+b.w)))
				if label == "" || b.x+b.w > m.width {
					t.Errorf("%v is not visible", b)
				}
			}
		})
	}
}

func TestSidebarCollapseHiddenByDefault(t *testing.T) {
	m := attached()
	m.sideWidth = 35
	for _, tc := range []struct {
		width int
		mode  string
	}{{128, "hide"}, {80, ""}} {
		m.width, m.sidebar = tc.width, tc.mode
		m.key(tea.KeyPressMsg{Code: 'b', Mod: tea.ModCtrl})
		view := ansi.Strip(m.View().Content)
		if !strings.Contains(view, "Navigation") || strings.Contains(view, "‹") || strings.Contains(strings.ToLower(view), "sidebar") {
			t.Fatal(view)
		}
		for _, hit := range m.draw().hits {
			if hit.name == "toggle" {
				t.Fatal("hidden toggle still clickable")
			}
		}
		m.key(tea.KeyPressMsg{Code: 's'})
		if m.side() != 35 || m.sidebar != tc.mode {
			t.Fatal("shortcut changed the sidebar or its saved preference")
		}
		m.quick()
		if strings.Contains(ansi.Strip(m.View().Content), "Toggle sidebar") {
			t.Fatal("sidebar toggle still in Quick Access")
		}
		m.open("")
	}
	m.width = 59
	if m.side() != 0 {
		t.Fatal("not enough room for navigation")
	}
}

func TestSidebarMouseAndPreference(t *testing.T) {
	m := attached()
	m.preferences = filepath.Join(t.TempDir(), "profile", "sidebar")
	m.mouse(tea.MouseClickMsg{Button: tea.MouseLeft, X: 29, Y: 2})
	m.mouse(tea.MouseMotionMsg{Button: tea.MouseLeft, X: 34, Y: 2})
	m.mouse(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: 34, Y: 2})
	restored := &model{width: 128, height: 38, preferences: m.preferences, collapsibleSidebar: true}
	restored.readSidebar()
	if restored.side() != 35 {
		t.Fatalf("width %d after drag", restored.side())
	}
	restored.width = 80
	if restored.side() != 0 {
		t.Fatal("did not collapse automatically")
	}
	top := restored.headerHeight()
	if !strings.HasPrefix(ansi.Strip(restored.draw().lines[top]), "╭ › Grand Central") {
		t.Fatal("missing expand button on Grand Central")
	}
	restored.mouse(tea.MouseClickMsg{Button: tea.MouseLeft, X: 2, Y: top})
	m.collapsibleSidebar = true
	m.readSidebar()
	m.width = 80
	if m.side() != 35 {
		t.Fatalf("explicit show on narrow screen: %d", m.side())
	}
	m.mouse(tea.MouseClickMsg{Button: tea.MouseLeft, X: 30, Y: 0})
	if m.side() != 0 || m.active == "" {
		t.Fatal("collapse detached a session or didn't hide navigation")
	}
	if !strings.HasPrefix(ansi.Strip(m.draw().lines[0]), "╭ › Session "+m.active) {
		t.Fatal("missing expand button on active session")
	}
	m.mouse(tea.MouseClickMsg{Button: tea.MouseLeft, X: 2, Y: 0})
	if m.side() != 35 || !m.attached {
		t.Fatal("expand did not restore the previous width and session")
	}
}

func TestInputOwnershipAndOrder(t *testing.T) {
	m := attached()
	m.busy = true
	ctrlB := tea.KeyPressMsg{Mod: tea.ModCtrl, Code: 'b'}
	key := func(k rune) { m.Update(tea.KeyPressMsg{Code: k, Text: string(k)}) }
	m.Update(tea.BlurMsg{})
	key('a')
	m.Update(tea.PasteMsg{Content: "not focused"})
	if m.View().Cursor != nil {
		t.Fatal("cursor visible when blurred")
	}
	m.Update(tea.FocusMsg{})
	if cur := m.View().Cursor; cur == nil || cur.X != 38 || cur.Y != 1 {
		t.Fatalf("cursor %+v", cur)
	}
	m.Update(ctrlB)
	key('q')
	key('y')
	m.Update(tea.PasteMsg{Content: "menu text"})
	if m.menu == nil || m.View().Cursor != nil {
		t.Fatal("menu didn't take focus")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	key('q')
	m.Update(ctrlB)
	m.Update(ctrlB)
	m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	m.Update(tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModAlt})
	m.Update(tea.PasteMsg{Content: "hello 界"})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m.Update(ctrlB)
	key('d')
	if m.active != "" || len(m.pending) != 3 {
		t.Fatalf("queued: %+v", m.pending)
	}
	for i, want := range []string{"q\x02\x03\x1b[1;3D", "hello 界", "\r"} {
		r := m.pending[i]
		if r.Text != want || r.ID != m.selected || (r.Op == "paste") != (i == 1) {
			t.Errorf("request %d: %+v", i, r)
		}
	}
}

func TestQuitOnlyThroughQuickAccess(t *testing.T) {
	m := attached()
	click := func(text string) bool {
		t.Helper()
		for y, line := range strings.Split(ansi.Strip(m.View().Content), "\n") {
			if before, _, ok := strings.Cut(line, text); ok {
				return m.mouse(tea.MouseClickMsg{Button: tea.MouseLeft, X: lipgloss.Width(before), Y: y})
			}
		}
		t.Fatalf("missing %q", text)
		return false
	}
	confirm := func() {
		t.Helper()
		if click("Quick Access") || click("Quit Terminal…") || !strings.Contains(ansi.Strip(m.View().Content), "Quit Terminal?") {
			t.Fatal("expected confirmation before quitting")
		}
	}
	if strings.Contains(ansi.Strip(m.View().Content), "Quit") {
		t.Fatal("quit outside Quick Access")
	}
	confirm()
	if m.key(tea.KeyPressMsg{Code: tea.KeyEnter}) || m.menu != nil || !m.attached {
		t.Fatal("Enter should default to Cancel and keep the session attached")
	}
	confirm()
	if m.key(tea.KeyPressMsg{Code: tea.KeyEsc}) || m.menu != nil {
		t.Fatal("Escape should dismiss confirmation")
	}
	confirm()
	if !click("Sessions keep running") || len(m.pending) != 0 {
		t.Fatal("confirmed quit should exit only Terminal")
	}
}

func TestNoDirectQuitShortcuts(t *testing.T) {
	m := attached()
	m.open("")
	for _, width := range []int{128, 28} {
		m.width = width
		for _, key := range []tea.KeyPressMsg{
			{Code: 'q'}, {Code: 'c', Mod: tea.ModCtrl}, {Code: 'b', Mod: tea.ModCtrl}, {Code: 'z'},
		} {
			if m.key(key) || m.menu != nil {
				t.Fatalf("%s bypassed Quick Access", key.String())
			}
		}
	}
	for _, code := range []rune{'/', tea.KeyEnter, tea.KeyDown} {
		if m.key(tea.KeyPressMsg{Code: code}) {
			t.Fatal("quit before confirmation on small screen")
		}
	}
	if !m.key(tea.KeyPressMsg{Code: tea.KeyEnter}) {
		t.Fatal("cannot quit through Quick Access on small screen")
	}
}

func TestLostReplyAndStaleScreen(t *testing.T) {
	m := attached()
	now := time.Now()
	m.send("input", "do not replay")
	m.receive(result{req: protocol.Request{Op: "input"}, err: errors.New("offline")}, now)
	m.send("input", "while offline")
	if m.online || len(m.pending) != 0 || m.next(now) != nil {
		t.Fatal("replaying after disconnect")
	}
	m.receive(result{req: protocol.Request{Op: "hello"}}, now)
	m.send("input", "before fresh screen")
	if len(m.pending) != 0 {
		t.Fatal("input before attachment")
	}
	m.open("other")
	m.receive(result{req: protocol.Request{Op: "attach", ID: m.selected + "old"},
		Reply: protocol.Reply{Terminal: &protocol.Terminal{Screen: "stale"}}}, now)
	if m.screen != nil || m.attached {
		t.Fatal("attached a stale response")
	}
}

func TestLaunchOnlyOnce(t *testing.T) {
	m := &model{launch: []string{"/bin/cat"}}
	hello := result{req: protocol.Request{Op: "hello"}}
	now := time.Now()
	m.receive(hello, now)
	if len(m.pending) != 1 || m.pending[0].Op != "start" || m.pending[0].Argv[0] != "/bin/cat" {
		t.Fatalf("expected one launch, got %+v", m.pending)
	}
	m.receive(result{req: m.pending[0], err: errors.New("lost acknowledgement")}, now)
	m.receive(hello, now)
	if len(m.pending) != 0 || m.changing {
		t.Fatal("replayed an unacknowledged launch")
	}
}

func TestTrackFormOwnsInput(t *testing.T) {
	m := attached()
	m.width, m.height, m.busy = 36, 10, true
	m.cwd = "/repo with spaces"
	m.act(action{name: "track"})
	if m.form != nil {
		t.Fatal("offered Track creation on a session-only Core")
	}
	m.tracks = true
	m.act(action{name: "track"})
	m.Update(tea.PasteMsg{Content: "Feature"})
	view := m.View()
	if view.Cursor != nil || !strings.Contains(ansi.Strip(view.Content), "Feature") || lipgloss.Width(view.Content) > 36 {
		t.Fatalf("narrow form: %s", view.Content)
	}
	m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: 22, Y: 3})
	m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: 15, Y: 4})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(m.pending) != 1 {
		t.Fatalf("queued: %+v", m.pending)
	}
	req := m.pending[0]
	if req.Op != "create_track" || req.Engine != "cursor" || req.Name != "Feature" || req.Dir != m.cwd {
		t.Fatalf("creation: %+v", req)
	}
	m.receive(result{req: req, err: errors.New("lost reply")}, time.Now())
	if m.form != nil || len(m.pending) != 0 || m.changing || !strings.Contains(m.notice, "uncertain") {
		t.Fatal("creation offered again after unknown delivery")
	}
}

func TestSessionSelection(t *testing.T) {
	m := attached()
	m.act(action{"open", m.active})
	if !m.attached || m.screen == nil {
		t.Fatal("selecting the open session cleared its screen")
	}
	m.open("")
	p := m.draw()
	line := p.lines[m.headerHeight()+3]
	term := cvt.NewEmulator(m.width, 2)
	defer term.Close()
	if _, err := term.Write([]byte(line)); err != nil {
		t.Fatal(err)
	}
	start := m.workspace() + 2
	for x := start; x < m.width-2; x++ {
		cell := term.CellAt(x, 0)
		if cell == nil || cell.Style.Bg == nil || cell.Style.Bg != term.CellAt(start, 0).Style.Bg {
			t.Fatalf("selection lost its background at column %d", x)
		}
	}
}

func TestScrollAndAlternateScreen(t *testing.T) {
	m := attached()
	m.height = 10
	m.screen.Scrollback = []string{"oldest", "older", "old"}
	m.scrollBy(20)
	v := m.View()
	if v.Cursor != nil || !strings.Contains(ansi.Strip(v.Content), "oldest") {
		t.Fatal("missing scrollback")
	}
	m.screen.Alternate = true
	m.scrollBy(20)
	if m.scroll != 0 || strings.Contains(ansi.Strip(m.View().Content), "oldest") {
		t.Fatal("primary history on alternate screen")
	}
	m.screen.CursorHidden = true
	if m.View().Cursor != nil {
		t.Fatal("child hid cursor")
	}
}
