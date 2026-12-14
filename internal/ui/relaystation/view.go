package relaystation

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/termtext"
	"github.com/bluegardenproject/tracks/internal/theme"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/ui/widget"
)

// FoldLines is how many lines of a long message show while it's folded.
const FoldLines = 3

// indent is where a message's lines start, after the selection mark.
const indent = "  "

// layout is the relay drawn as body lines: which message each line
// belongs to (-1 for none), and each message's first and last line.
type layout struct {
	lines       []string
	owner       []int
	heads, ends []int
	// spans are the links on each line, by line.
	spans [][]linkSpan
}

func (m Model) fg(t theme.Token) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(m.palette.Color(t))
}

// layout draws every message: its head, the question it answers, its
// refs, then its body, folded unless it's open, a blank line between
// messages.
func (m Model) layout() layout {
	var l layout
	add := func(line string, owner int) {
		l.lines = append(l.lines, line)
		l.owner = append(l.owner, owner)
		l.spans = append(l.spans, nil)
	}
	width := max(1, m.width-4-len(indent))
	for i, msg := range m.msgs {
		if i > 0 {
			add("", -1)
		}
		l.heads = append(l.heads, len(l.lines))
		mark := indent
		if i == m.selected {
			mark = m.fg(theme.TextAccent).Render("▌") + " "
		}
		if msg.Kind == relay.Notice {
			add(mark+m.fg(theme.TextFaint).Render(m.when(msg.At))+" "+m.fg(theme.TextMuted).Render(firstLine(clean(msg.Body))), i)
			l.ends = append(l.ends, len(l.lines)-1)
			continue
		}
		add(mark+m.head(msg), i)
		if msg.ReplyTo != 0 {
			add(indent+m.fg(theme.TextMuted).Render(fit(m.answers(msg.ReplyTo), width)), i)
		}
		for _, line := range m.refLines(msg.Refs, width) {
			add(indent+line.text, i)
			for _, sp := range line.spans {
				l.spans[len(l.spans)-1] = append(l.spans[len(l.spans)-1], linkSpan{len(indent) + sp.x0, len(indent) + sp.x1, sp.link})
			}
		}
		body := strings.Split(lipgloss.Wrap(clean(strings.TrimRight(msg.Body, "\n")), width, ""), "\n")
		shown := body
		if !m.open[msg.ID] && len(body) > FoldLines+1 {
			shown = body[:FoldLines]
		}
		for _, line := range shown {
			add(indent+m.fg(theme.TextDefault).Render(line), i)
		}
		switch {
		case len(shown) < len(body):
			add(indent+m.fg(theme.TextFaint).Render(fmt.Sprintf("… %d more lines · Enter opens", len(body)-len(shown))), i)
		case m.open[msg.ID] && len(body) > FoldLines+1:
			add(indent+m.fg(theme.TextFaint).Render("Enter folds"), i)
		}
		l.ends = append(l.ends, len(l.lines)-1)
	}
	return l
}

// who is handle as a message shows it, in style: @handle, then a plugin
// train's label, muted.
func (m Model) who(handle string, style lipgloss.Style) string {
	out := style.Render("@" + clean(handle))
	if label := m.labels[handle]; label != "" {
		out += " " + m.fg(theme.TextMuted).Render(clean(label))
	}
	return out
}

// head is a message's first line: when, from whom to whom, its kind,
// its outcome, and whether it waits for its pointer.
func (m Model) head(msg relay.Message) string {
	to := m.fg(theme.TextDefault).Render("everyone")
	if msg.To != "" {
		to = m.who(msg.To, m.fg(theme.TextDefault))
	}
	parts := []string{
		m.fg(theme.TextFaint).Render(m.when(msg.At)),
		m.who(msg.From, m.fg(theme.TextDefault).Bold(true)) + m.fg(theme.TextMuted).Render(" → ") + to,
		widget.Badge(m.palette, kindStatus(msg.Kind)),
	}
	if msg.Outcome != "" {
		parts = append(parts, widget.Badge(m.palette, outcomeStatus(msg.Outcome)))
	}
	if m.waiting[msg.ID] {
		parts = append(parts, widget.Badge(m.palette, notDelivered))
	}
	return strings.Join(parts, " ")
}

// notDelivered marks a message still waiting for its pointer.
var notDelivered = track.Status{ID: "not-delivered", Label: "not delivered", Badge: track.BadgeWarning}

// kindStatus is a message's kind as a badge: a question waits on
// someone, the rest inform.
func kindStatus(k relay.Kind) track.Status {
	badge := track.BadgeInfo
	if k == relay.Question {
		badge = track.BadgeWarning
	}
	return track.Status{ID: string(k), Label: string(k), Badge: badge}
}

// outcomeStatus is a message's outcome as a badge: pass and done
// succeed, blocked fails, needs-input waits on someone.
func outcomeStatus(o relay.Outcome) track.Status {
	badge := track.BadgeInfo
	switch o {
	case relay.Pass, relay.Done:
		badge = track.BadgeSuccess
	case relay.Blocked:
		badge = track.BadgeDanger
	case relay.NeedsInput:
		badge = track.BadgeWarning
	}
	return track.Status{ID: string(o), Label: clean(string(o)), Badge: badge}
}

// refLine is a line of refs and the links on it.
type refLine struct {
	text  string
	spans []linkSpan
}

// refLines are a message's refs, packed into lines of width: its PRs as
// owner/name#123, each a link to the PR (with " (watching)" for attached
// PRs), its other URLs as their host and path's start, each a link, then
// its files.
func (m Model) refLines(refs relay.Refs, width int) []refLine {
	type item struct{ label, suffix, link string }
	var items []item
	for _, pr := range refs.PRs {
		it := item{label: "PR " + clean(relay.PRLabel(pr))}
		if m.attached[pr] {
			it.suffix = " (watching)"
		}
		if relay.CheckRefs(relay.Refs{PRs: []string{pr}}) == nil {
			it.link = pr
		}
		items = append(items, it)
	}
	for _, u := range refs.URLs {
		it := item{label: clean(relay.URLLabel(u))}
		if relay.CheckRefs(relay.Refs{URLs: []string{u}}) == nil {
			it.link = u
		}
		items = append(items, it)
	}
	for _, f := range refs.Files {
		items = append(items, item{label: clean(f)})
	}
	const sep = " · "
	sepWidth := lipgloss.Width(sep)
	var lines []refLine
	var cur refLine
	used := 0
	flush := func() {
		if used > 0 {
			lines = append(lines, cur)
		}
		cur, used = refLine{}, 0
	}
	for _, it := range items {
		st := m.fg(theme.TextMuted)
		if it.link != "" {
			st = m.fg(theme.TextAccent).Underline(true).Hyperlink(it.link)
		}
		w := lipgloss.Width(it.label) + lipgloss.Width(it.suffix)
		if w > width {
			// Too long for a line of its own: wrapped, at its slashes
			// where it can be.
			flush()
			for _, part := range strings.Split(lipgloss.Wrap(it.label+it.suffix, width, "/"), "\n") {
				line := refLine{text: st.Render(part)}
				if it.link != "" {
					line.spans = []linkSpan{{0, lipgloss.Width(part), it.link}}
				}
				lines = append(lines, line)
			}
			continue
		}
		if used > 0 && used+sepWidth+w > width {
			flush()
		}
		if used > 0 {
			cur.text += m.fg(theme.TextFaint).Render(sep)
			used += sepWidth
		}
		if it.link != "" {
			cur.spans = append(cur.spans, linkSpan{used, used + lipgloss.Width(it.label), it.link})
		}
		cur.text += st.Render(it.label)
		if it.suffix != "" {
			cur.text += m.fg(theme.TextMuted).Render(it.suffix)
		}
		used += w
	}
	flush()
	return lines
}

// answers is the line under an answer's head naming the question it
// answers: who asked it, and its first line.
func (m Model) answers(id int64) string {
	for _, q := range m.msgs {
		if q.ID == id {
			what := "question"
			if q.Kind == relay.Report {
				what = "report"
			}
			return "↩ answers @" + clean(q.From) + "'s " + what + ": " + firstLine(clean(strings.TrimSpace(q.Body)))
		}
	}
	return fmt.Sprintf("↩ answers #%d", id)
}

// fit is s cut to width cells, an ellipsis ending it when cut.
func fit(s string, width int) string {
	if lipgloss.Width(s) <= width {
		return s
	}
	var b strings.Builder
	used := 0
	for _, r := range s {
		w := lipgloss.Width(string(r))
		if used+w > width-1 {
			break
		}
		b.WriteRune(r)
		used += w
	}
	return b.String() + "…"
}

// when is t as the Relay Station shows it: the time alone today, the
// day too before.
func (m Model) when(t time.Time) string {
	t, now := t.Local(), m.now().Local()
	if y, d := t.YearDay(), now.YearDay(); y == d && t.Year() == now.Year() {
		return t.Format("15:04")
	}
	return t.Format("Jan 2 15:04")
}

// clean is s without escape sequences, control characters or invisible
// format characters, so a sender's escapes can't restyle or move the
// screen; tabs become spaces.
func clean(s string) string {
	return strings.ReplaceAll(termtext.Multiline(s), "\t", "    ")
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

// View implements tea.Model.
func (m Model) View() tea.View {
	v := tea.NewView(m.render())
	v.MouseMode = tea.MouseModeCellMotion
	v.AltScreen = true
	return v
}

func (m Model) render() string {
	if m.width == 0 || m.height == 0 {
		return ""
	}
	var body []string
	switch {
	case m.err != "":
		body = strings.Split(lipgloss.Wrap(clean("Couldn't read the relay: "+m.err), max(1, m.width-4), ""), "\n")
		for i, line := range body {
			body[i] = m.fg(theme.StateDangerText).Render(line)
		}
	case !m.loaded:
		body = []string{m.fg(theme.TextMuted).Render("Reading the relay…")}
	case len(m.msgs) == 0:
		body = []string{m.fg(theme.TextMuted).Render("No messages on this track's relay yet.")}
	default:
		lines := m.layout().lines
		body = lines[min(m.top, len(lines)):min(m.top+m.rows(), len(lines))]
	}
	title := "Relay Station"
	switch n := len(m.msgs); {
	case m.err != "":
	case n == 1:
		title += " · 1 message"
	case n > 1:
		title += fmt.Sprintf(" · %d messages", n)
	}
	var lines []string
	border, keys := theme.OverlayBorderFocus, Keys
	if len(m.inbox.decisions) > 0 && m.err == "" {
		lines = append(lines, m.inboxFrame()...)
	}
	if len(m.plans.plans) > 0 && m.err == "" {
		lines = append(lines, m.plansFrame()...)
	}
	switch {
	case m.inbox.focused && m.err == "":
		border, keys = theme.OverlayBorder, InboxKeys
	case m.plans.focused && m.err == "":
		border, keys = theme.OverlayBorder, PlansKeys
	case len(m.inbox.decisions) > 0 && m.err == "":
		keys = append([]widget.KeyHelp{{Key: "Tab", Help: "decisions"}}, Keys...)
	case len(m.plans.plans) > 0 && m.err == "":
		keys = append([]widget.KeyHelp{{Key: "Tab", Help: "merge plans"}}, Keys...)
	}
	if m.pick != nil {
		lines = append(lines, m.pickFrame()...)
		border, keys = theme.OverlayBorder, PickKeys
	}
	lines = append(lines, widget.Frame(m.palette, title, body, m.width, m.height-1-len(lines), border)...)
	hints := m.hints(keys)
	if m.notice != "" {
		hints = m.noticeRow()
	}
	lines = append(lines, hints)
	return strings.Join(lines, "\n")
}
