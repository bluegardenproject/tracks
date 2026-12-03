package relaystation

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/theme"
	"github.com/bluegardenproject/tracks/internal/ui/widget"
)

// PickKeys are the link picker's keys, for the hint row.
var PickKeys = []widget.KeyHelp{
	{Key: "1-9", Help: "open"}, {Key: "↑/↓", Help: "choose"}, {Key: "Enter", Help: "open"}, {Key: "Esc", Help: "close"},
}

// linkSpan is a link on a line: the columns x0 to x1 of the body.
type linkSpan struct {
	x0, x1 int
	link   string
}

// pickerRows is the most links the picker shows at once, one key each.
const pickerRows = 9

// picker is the list of a message's links the user chooses from.
type picker struct {
	links []string
	sel   int
}

// openedMsg is the result of opening a link.
type openedMsg struct{ err error }

// links are the links of message i: its PRs, then its other URLs.
func (m Model) links(i int) []string {
	if i < 0 || i >= len(m.msgs) {
		return nil
	}
	refs := m.msgs[i].Refs
	var out []string
	for _, pr := range refs.PRs {
		if relay.CheckRefs(relay.Refs{PRs: []string{pr}}) == nil {
			out = append(out, pr)
		}
	}
	for _, u := range refs.URLs {
		if relay.CheckRefs(relay.Refs{URLs: []string{u}}) == nil {
			out = append(out, u)
		}
	}
	return out
}

// linkLabel is a link as the picker names it.
func linkLabel(link string) string {
	if relay.CheckRefs(relay.Refs{PRs: []string{link}}) == nil {
		return "PR " + clean(relay.PRLabel(link))
	}
	return clean(relay.URLLabel(link))
}

// linkAt is the link drawn at column x of row y of the popup, "" for
// none.
func (m Model) linkAt(x, y int) string {
	line := m.lineAt(y)
	if line < 0 {
		return ""
	}
	// The frame's border and padding take two columns.
	x -= 2
	for _, sp := range m.layout().spans[line] {
		if x >= sp.x0 && x < sp.x1 {
			return sp.link
		}
	}
	return ""
}

// openLink opens link with the Open action, and tells how it went.
func (m Model) openLink(link string) tea.Cmd {
	open := m.acts.Open
	if open == nil {
		return nil
	}
	return func() tea.Msg { return openedMsg{err: open(link)} }
}

// openSelected opens the selected message's link: the one it has, or
// the one the user picks of its several.
func (m Model) openSelected() (Model, tea.Cmd) {
	if m.acts.Open == nil {
		return m, nil
	}
	links := m.links(m.selected)
	switch len(links) {
	case 0:
		m.notice = "This message has no link."
		return m, nil
	case 1:
		return m, m.openLink(links[0])
	}
	m.pick = &picker{links: links}
	return m.clampTop(), nil
}

// clampTop keeps the scroll within what the relay's frame shows, as the
// picker takes rows or gives them back.
func (m Model) clampTop() Model {
	m.top = min(m.top, m.maxTop())
	return m.reveal()
}

// pickKey is a key while the picker is open.
func (m Model) pickKey(key string) (tea.Model, tea.Cmd) {
	p := *m.pick
	switch key {
	case "esc", "q", "ctrl+c":
		m.pick = nil
		return m.clampTop(), nil
	case "up", "k":
		p.sel = max(0, p.sel-1)
	case "down", "j":
		p.sel = min(len(p.links)-1, p.sel+1)
	case "enter":
		return m.pickAt(p.sel)
	default:
		if len(key) == 1 && key[0] >= '1' && key[0] <= '9' {
			return m.pickAt(int(key[0] - '1'))
		}
	}
	m.pick = &p
	return m, nil
}

// pickAt closes the picker and opens its link i, if there's one.
func (m Model) pickAt(i int) (tea.Model, tea.Cmd) {
	p := m.pick
	m.pick = nil
	m = m.clampTop()
	if i < 0 || i >= len(p.links) {
		return m, nil
	}
	return m, m.openLink(p.links[i])
}

// pickHeight is the rows the picker takes, 0 when it's closed.
func (m Model) pickHeight() int {
	if m.pick == nil {
		return 0
	}
	return m.pickRows() + 2
}

// pickRows is how many links the picker shows: up to pickerRows, fewer
// when the popup is too short for them and the relay's least rows.
func (m Model) pickRows() int {
	room := m.height - 1 - m.inboxHeight() - m.plansHeight() - 2 - (minRelayRows + 2)
	return max(1, min(len(m.pick.links), pickerRows, room))
}

// pickClick is a click at row y while the picker is open: on one of its
// links, it opens it; anywhere else it closes the picker.
func (m Model) pickClick(y int) (tea.Model, tea.Cmd) {
	i := y - (m.inboxHeight() + m.plansHeight()) - 1 + m.pickTop()
	if y-(m.inboxHeight()+m.plansHeight()) < 1 || i >= len(m.pick.links) || i >= m.pickTop()+m.pickRows() {
		i = -1
	}
	return m.pickAt(i)
}

// pickTop is the first link the picker shows.
func (m Model) pickTop() int { return max(0, m.pick.sel-(m.pickRows()-1)) }

// pickFrame draws the picker: a numbered row for each link it shows,
// the chosen one marked.
func (m Model) pickFrame() []string {
	p := m.pick
	top := m.pickTop()
	var body []string
	for i := top; i < min(len(p.links), top+m.pickRows()); i++ {
		mark, key := indent, "  "
		if i == p.sel {
			mark = m.fg(theme.TextAccent).Render("▌") + " "
		}
		if i < 9 {
			key = fmt.Sprintf("%d ", i+1)
		}
		body = append(body, mark+m.fg(theme.TextFaint).Render(key)+m.fg(theme.TextAccent).Underline(true).Render(fit(linkLabel(p.links[i]), max(1, m.width-4-len(indent)-2))))
	}
	return widget.Frame(m.palette, "Open a link", body, m.width, m.pickHeight(), theme.OverlayBorderFocus)
}

// noticeRow is the hint row's place taken by why a link didn't open.
func (m Model) noticeRow() string {
	return " " + m.fg(theme.StateDangerText).Render(fit(strings.TrimSpace(clean(m.notice)), max(1, m.width-2)))
}

// hints is the hint row for keys: while the relay has the keys, "o link"
// when the selected message has one; the scroll keys go first when it's
// too wide.
func (m Model) hints(keys []widget.KeyHelp) string {
	relayKeys := m.pick == nil && !m.inbox.focused && !m.plans.focused && m.err == ""
	if i := slices.IndexFunc(keys, func(k widget.KeyHelp) bool { return k.Key == "Enter" }); relayKeys && i >= 0 &&
		m.acts.Open != nil && len(m.links(m.selected)) > 0 {
		keys = slices.Insert(slices.Clone(keys), i+1, widget.KeyHelp{Key: "o", Help: "link"})
	}
	row := func(keys []widget.KeyHelp) string {
		return " " + widget.Hints(m.fg(theme.TextAccent), m.fg(theme.TextFaint), keys)
	}
	out := row(keys)
	if lipgloss.Width(out) > m.width {
		out = row(slices.DeleteFunc(slices.Clone(keys), func(k widget.KeyHelp) bool { return k.Key == "PgUp/PgDn" }))
	}
	return lipgloss.NewStyle().MaxWidth(m.width).Render(out)
}
