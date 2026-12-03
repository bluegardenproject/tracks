package relaystation

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/bluegardenproject/tracks/internal/theme"
	"github.com/bluegardenproject/tracks/internal/ui/widget"
)

// minRelayRows is the least the relay's frame keeps below the inbox.
const minRelayRows = 3

// inboxDrawn is the inbox's frame inside: its lines, each button's row
// and where it starts and ends, and the reply field's row.
type inboxDrawn struct {
	lines              []string
	rows, starts, ends []int
	replyRow           int
	// links are the decision's links, by row.
	links []rowLink
}

// rowLink is a link on a row of the inbox: its columns x0 to x1.
type rowLink struct {
	row int
	linkSpan
}

// inboxHeight is the inbox frame's height, its borders included; 0
// without decisions, or while an error hides it.
func (m Model) inboxHeight() int {
	if len(m.inbox.decisions) == 0 || m.err != "" {
		return 0
	}
	return len(m.drawInbox().lines) + 2
}

// inboxMost is the most lines the inbox's inside ever takes: the popup
// less its hint row, its own border, the merge plans frame and the
// relay's least.
func (m Model) inboxMost() int { return max(1, m.height-1-2-m.plansHeight()-(minRelayRows+2)) }

// inboxRows is the most lines the inbox's inside may take for the body
// to grow into: half the popup, inboxMost while the body is unfolded.
func (m Model) inboxRows() int {
	if m.inbox.unfold {
		return m.inboxMost()
	}
	return min(m.inboxMost(), max(1, max(8, m.height/2)-2))
}

// drawInbox draws the decision shown: its question and when it was
// asked, its body (folded to what fits), its refs, its buttons and the
// reply field, and why the last answer failed.
func (m Model) drawInbox() inboxDrawn {
	in := m.inbox
	d, ok := in.shown()
	if !ok {
		return inboxDrawn{}
	}
	width := max(1, m.width-4-len(indent))
	var head []string
	for _, line := range strings.Split(lipgloss.Wrap(clean(d.Question), width, ""), "\n") {
		head = append(head, indent+m.fg(theme.TextDefault).Bold(true).Render(line))
	}
	head = append(head, indent+m.fg(theme.TextFaint).Render("asked "+m.when(d.At)))
	var links []rowLink
	for _, line := range m.refLines(d.Refs, width) {
		for _, sp := range line.spans {
			links = append(links, rowLink{len(head), linkSpan{len(indent) + sp.x0, len(indent) + sp.x1, sp.link}})
		}
		head = append(head, indent+line.text)
	}
	kept := len(head)

	var foot []string
	buttons := make([]widget.Button, 0, len(d.Options)+1)
	for i, o := range d.Options {
		b := widget.NewButton(clean(o), widget.ButtonDefault)
		b.Hover = in.focused && in.control == i
		if b.Hover {
			b.Kind = widget.ButtonAccent
		}
		buttons = append(buttons, b)
	}
	chat := widget.NewButton("Chat about this", widget.ButtonDefault)
	chat.Hover = in.focused && in.control == in.chat()
	if chat.Hover {
		chat.Kind = widget.ButtonAccent
	}
	buttons = append(buttons, chat)
	foot = append(foot, "")
	rows, starts := buttonRows(buttons, width)
	first := len(foot)
	for r := 0; r <= rows[len(rows)-1]; r++ {
		var row []widget.Button
		for i, b := range buttons {
			if rows[i] == r {
				row = append(row, b)
			}
		}
		line, _ := widget.ButtonRow(m.palette, row...)
		foot = append(foot, indent+line)
	}
	label := "Reply "
	field := widget.Input(m.palette, in.reply, max(1, width-len(label)-2), theme.TextFaint)
	foot = append(foot, indent+m.fg(theme.TextMuted).Render(label)+field)
	switch {
	case in.sending:
		foot = append(foot, indent+m.fg(theme.TextMuted).Render("Sending your answer…"))
	case in.notice != "":
		for _, line := range strings.Split(lipgloss.Wrap(clean(in.notice), width, ""), "\n") {
			foot = append(foot, indent+m.fg(theme.StateDangerText).Render(line))
		}
	}

	var body []string
	if b := strings.Trim(d.Body, "\n"); strings.TrimSpace(b) != "" {
		body = []string{""}
		for _, line := range strings.Split(lipgloss.Wrap(clean(b), width, ""), "\n") {
			body = append(body, indent+m.fg(theme.TextDefault).Render(line))
		}
	}
	room := m.inboxRows() - len(head) - len(foot)
	switch {
	case len(body) > room && room <= 0:
		body = nil
	case len(body) > room:
		keep := room - 1
		more := len(body) - keep
		body = append(body[:keep], indent+m.fg(theme.TextFaint).Render(fmt.Sprintf("… %d more lines · b shows all", more)))
	case in.unfold && len(body) > 0 && len(body) < room:
		body = append(body, indent+m.fg(theme.TextFaint).Render("b folds"))
	}
	// A popup too short for the question and the buttons cuts the
	// question, so the relay keeps its rows.
	if over := len(head) + len(body) + len(foot) - m.inboxMost(); over > 0 && len(head) > 1 {
		kept = max(1, len(head)-over-1)
		head = append(head[:kept], indent+m.fg(theme.TextFaint).Render("…"))
	}

	lines := append(append(head, body...), foot...)
	out := inboxDrawn{lines: lines[:min(len(lines), m.inboxMost())]}
	for _, l := range links {
		if l.row < kept && l.row < len(out.lines) {
			out.links = append(out.links, l)
		}
	}
	top := len(head) + len(body) + first
	out.replyRow = top + rows[len(rows)-1] + 1
	for i, b := range buttons {
		out.rows = append(out.rows, top+rows[i])
		out.starts = append(out.starts, len(indent)+starts[i])
		out.ends = append(out.ends, len(indent)+starts[i]+b.Width())
	}
	return out
}

// buttonRows packs buttons into rows width wide, ButtonGap apart: each
// button's row, from 0, and where it starts in its row. A button wider
// than width has a row of its own.
func buttonRows(buttons []widget.Button, width int) (rows, starts []int) {
	row, x := 0, 0
	for _, b := range buttons {
		if x > 0 && x+widget.ButtonGap+b.Width() > width {
			row, x = row+1, 0
		}
		if x > 0 {
			x += widget.ButtonGap
		}
		rows, starts = append(rows, row), append(starts, x)
		x += b.Width()
	}
	return rows, starts
}

// inboxTitle is the inbox frame's title: the decision's number, and
// which of how many when there are more.
func (m Model) inboxTitle() string {
	d, _ := m.inbox.shown()
	title := fmt.Sprintf("Your decision · #%d", d.ID)
	if n := len(m.inbox.decisions); n > 1 {
		title += fmt.Sprintf(" · %d of %d · [ ] switch", m.inbox.current+1, n)
	}
	return title
}

// inboxFrame is the inbox drawn in its frame, focused or not.
func (m Model) inboxFrame() []string {
	border := theme.BorderAccent
	if m.inbox.focused {
		border = theme.BorderFocus
	}
	drawn := m.drawInbox()
	return widget.BorderTitledFrame(m.palette, m.inboxTitle(), drawn.lines, m.width, len(drawn.lines)+2, border)
}

// inboxClick is the control at x, y of the popup, -1 for none: a
// button's index, or the reply field.
func (m Model) inboxClick(x, y int) int {
	h := m.inboxHeight()
	if h == 0 || m.err != "" || y < 1 || y >= h-1 {
		return -1
	}
	drawn := m.drawInbox()
	row, col := y-1, x-2
	if row == drawn.replyRow {
		return m.inbox.replyField()
	}
	for i := range drawn.starts {
		if row == drawn.rows[i] && col >= drawn.starts[i] && col < drawn.ends[i] {
			return i
		}
	}
	return -1
}
