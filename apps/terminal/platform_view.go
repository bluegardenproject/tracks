package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/bluegardenproject/tracks/internal/termtext"
	"github.com/bluegardenproject/tracks/internal/theme"
	"github.com/bluegardenproject/tracks/internal/ui/widget"
	"github.com/bluegardenproject/tracks/packages/protocol"
	"github.com/charmbracelet/x/ansi"
)

// The frame leaves height-6 interior rows; two hold the tabs and summary.
func (m *model) teamRows() int { return max(1, m.height-8) }

func one(s string) string { return termtext.SingleLine(s) }

func (p *page) buttonID(x, y int, label, name, id string, kind widget.ButtonKind, disabled bool) string {
	b := widget.NewButton(label, kind)
	b.Disabled = disabled
	if !disabled {
		b.Hover = p.hover(x, y, b.Width())
		p.hits = append(p.hits, hit{x, y, b.Width(), action{name, id}})
	}
	return b.View(palette)
}

func stateToken(state string) theme.Token {
	switch state {
	case "running":
		return theme.StateInfoText
	case "reported":
		return theme.TextAccentAttention
	case "done", "accepted", "complete", "completed", "merged":
		return theme.StateSuccessText
	case "failed", "blocked", "cancelled", "canceled", "rejected":
		return theme.StateWarningText
	}
	return theme.TableTextMuted
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func (m *model) wrap(text string, w int) []string {
	text = strings.ReplaceAll(termtext.Multiline(text), "\t", "    ")
	return strings.Split(ansi.Wrap(text, max(1, w), ""), "\n")
}

type textLines struct {
	lines []string
	w     int
	m     *model
}

func (t *textLines) field(name, value string) {
	if value != "" {
		t.lines = append(t.lines, t.m.wrap(fmt.Sprintf("%-10s %s", name, one(value)), t.w)...)
	}
}

func (t *textLines) block(name, value string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	t.lines = append(t.lines, "", name)
	for _, l := range t.m.wrap(value, t.w-2) {
		t.lines = append(t.lines, "  "+l)
	}
}

func (m *model) assignmentLines(t *textLines, a protocol.Assignment) {
	session := "none live"
	if id := m.participant(a); id != "" {
		session = id
	} else if a.Session != "" {
		session = a.Session + " (not listed yet)"
	}
	t.field("ID", a.ID)
	t.field("Role", a.Role)
	t.field("State", a.State)
	t.field("Agent", agentLabel(a.Agent))
	t.field("Session", session)
	t.field("Needs", strings.Join(a.Needs, ", "))
	t.field("Base", a.Base)
	t.field("Branch", a.Branch)
	t.field("Revision", a.Revision)
	t.block("Objective", a.Objective)
	t.block("Criteria", a.Criteria)
	t.block("Evidence", a.Evidence)
	t.block("Problem", a.Problem)
}

func (m *model) decisionLines(t *textLines, d protocol.RelayEvent) {
	team := m.platform.team
	t.field("Decision", fmt.Sprintf("#%d from %s", d.Number, d.From))
	t.block("Question", d.Text)
	t.lines = append(t.lines, "", "Choices")
	for i, o := range d.Options {
		t.lines = append(t.lines, m.wrap(fmt.Sprintf("  %d. %s", i+1, one(o)), t.w)...)
	}
	if len(d.Options) == 0 {
		t.lines = append(t.lines, "  none offered")
	}
	i := slices.IndexFunc(team.Assignments, func(a protocol.Assignment) bool { return d.From != "" && (a.ID == d.From || a.Session == d.From) })
	if i >= 0 {
		a := team.Assignments[i]
		t.block("Asked by", fmt.Sprintf("%s · %s · %s", a.ID, a.Role, a.State))
		t.block("Objective", a.Objective)
		t.block("Criteria", a.Criteria)
		t.block("Evidence", a.Evidence)
		t.block("Problem", a.Problem)
	}
	var recent []protocol.RelayEvent
	for _, e := range team.Messages {
		if e.Number != d.Number && (e.From == d.From || e.To == d.From) {
			recent = append(recent, e)
		}
	}
	if len(recent) > 0 {
		t.lines = append(t.lines, "", "Recent from this participant")
		for _, e := range recent[max(0, len(recent)-3):] {
			t.lines = append(t.lines, m.wrap(fmt.Sprintf("  #%d %s → %s · %s: %s", e.Number, one(e.From), one(e.To), one(e.Kind), one(e.Text)), t.w)...)
		}
	}
}

func (m *model) planLines(t *textLines) {
	team := m.platform.team
	if len(team.History) == 0 {
		t.lines = append(t.lines, "No plan recorded yet")
	}
	for _, c := range slices.Backward(team.History) {
		head := fmt.Sprintf("Plan v%d", c.Version)
		if c.Version == team.Version {
			head += " · current"
		}
		t.lines = append(t.lines, "", head)
		if c.Reason != "" {
			t.lines = append(t.lines, m.wrap("  "+one(c.Reason), t.w)...)
		}
		for _, b := range c.Briefs {
			line := fmt.Sprintf("  %s · %s", one(b.ID), one(b.Role))
			if len(b.Needs) > 0 {
				line += " · after " + one(strings.Join(b.Needs, ", "))
			}
			t.lines = append(t.lines, m.wrap(line, t.w)...)
			for _, text := range []string{b.Objective, "Criteria: " + b.Criteria} {
				if text == "Criteria: " {
					continue
				}
				for _, l := range m.wrap(text, t.w-4) {
					t.lines = append(t.lines, "    "+l)
				}
			}
		}
	}
}

func (m *model) activityLines(t *textLines) {
	team := m.platform.team
	if len(team.Messages) == 0 {
		t.lines = append(t.lines, "No relay activity yet")
	}
	pending := pendingDecisions(team)
	for _, e := range slices.Backward(team.Messages) {
		head := fmt.Sprintf("#%d %s → %s · %s", e.Number, one(e.From), one(e.To), one(e.Kind))
		if e.ReplyTo != 0 {
			head += fmt.Sprintf(" · reply to #%d", e.ReplyTo)
		}
		if slices.ContainsFunc(pending, func(d protocol.RelayEvent) bool { return d.Number == e.Number }) {
			head += " · waiting for you"
		}
		t.lines = append(t.lines, "", head)
		for _, l := range m.wrap(e.Text, t.w-2) {
			t.lines = append(t.lines, "  "+l)
		}
		if len(e.Options) > 0 {
			t.lines = append(t.lines, m.wrap("  Options: "+one(strings.Join(e.Options, " | ")), t.w)...)
		}
	}
}

// teamLines is the text of a detail page, the plan or the activity.
func (m *model) teamLines() []string {
	p := m.platform
	t := &textLines{w: max(1, m.width-4), m: m}
	switch {
	case p.team == nil:
	case p.detail == "assignment":
		if a, ok := p.assignment(p.subject); ok {
			m.assignmentLines(t, a)
		}
	case p.detail == "decision":
		if d, ok := p.pending(p.event); ok {
			m.decisionLines(t, d)
		}
	case p.tab == tabPlan:
		m.planLines(t)
	case p.tab == tabActivity:
		m.activityLines(t)
	}
	return t.lines
}

func (m *model) disclosure(w int) []string {
	engine := "the Main's engine and model"
	if i := m.index(m.platform.main); i >= 0 && m.sessions[i].Track != nil {
		engine = agentLabel(protocol.Agent{Engine: m.sessions[i].Track.Engine, Model: m.sessions[i].Track.Model})
	}
	lines := []string{fg(theme.TextAccent, "Delegation is not enabled for "+one(m.mainLabel())), ""}
	for _, s := range []string{
		fmt.Sprintf("Enabling lets this Main start Side Tracks and Trains: up to %d live and %d in total.", enableLive, enableTotal),
		"They run on " + engine + " and can incur charges.",
		"Nothing is enabled automatically. Press e or click Enable to confirm.",
	} {
		lines = append(lines, m.wrap(s, w)...)
	}
	return lines
}

func (m *model) teamTabs(p *page, w int) string {
	pl := m.platform
	counts := []string{strconv.Itoa(len(pl.team.Assignments)), strconv.Itoa(len(pendingDecisions(pl.team))),
		"v" + strconv.Itoa(pl.team.Version), strconv.Itoa(len(pl.team.Messages))}
	names := [][]string{{"Participants", "Decisions", "Plan", "Activity"}, {"Team", "Asks", "Plan", "Log"}}
	set := names[0]
	if 4*4+len(strings.Join(set, "")+strings.Join(counts, ""))+8 > w {
		set = names[1]
	}
	var line strings.Builder
	x := 2
	for i, name := range set {
		text := name + " " + counts[i]
		kind := widget.ButtonDefault
		if i == pl.tab && pl.detail == "" {
			kind = widget.ButtonAccent
		}
		if x+len(text)+2 > m.width-2 {
			break
		}
		line.WriteString(p.buttonID(x, 1, text, "team-tab", strconv.Itoa(i), kind, false) + " ")
		x += len(text) + 3
	}
	return line.String()
}

func (m *model) teamList(p *page, body []string, w int) []string {
	pl := m.platform
	rows := max(1, m.height-9)
	first, second := max(18, min(34, w/3)), 7
	if pl.tab == tabDecisions {
		first, second = 5, 17
	}
	type row struct{ id, role, state, rest string }
	var list []row
	heading := ""
	switch pl.tab {
	case tabParticipants:
		heading = pad("   Participant", first+3) + pad("Role", 7) + pad("State", 12) + "Needs"
		list = append(list, row{"Main · " + m.mainLabel(), "main", "", ""})
		for _, a := range pl.team.Assignments {
			rest := ""
			if len(a.Needs) > 0 {
				rest = "needs " + strings.Join(a.Needs, ", ")
			}
			if a.Problem != "" {
				rest = "! " + a.Problem
			}
			list = append(list, row{a.ID, a.Role, a.State, rest})
		}
	case tabDecisions:
		heading = "   #    From             Question"
		for _, d := range pendingDecisions(pl.team) {
			list = append(list, row{strconv.Itoa(d.Number), d.From, "", d.Text})
		}
		if len(list) == 0 {
			return append(body, fg(theme.TextMuted, "No decisions are waiting for you."))
		}
	}
	body = append(body, fg(theme.TableTextMuted, pad(heading, w)))
	for i := max(0, pl.row-rows+1); i < len(list) && len(body) < 2+rows+1; i++ {
		r := list[i]
		y := 1 + len(body)
		p.hits = append(p.hits, hit{2, y, w, action{"team-row", strconv.Itoa(i)}})
		fill := lipgloss.NewStyle()
		mark := "   "
		if i == pl.row {
			mark = " › "
			fill = fill.Background(palette.Color(theme.TableBgSelected))
		} else if p.hover(2, y, w) {
			fill = fill.Background(palette.Color(theme.TableBgHighlight))
		}
		text := fill.Foreground(palette.Color(theme.TableTextDefault))
		line := text.Render(pad(widget.Cut(mark+one(r.id), first+2), first+3)) + text.Render(pad(widget.Cut(one(r.role), second-1), second))
		stateW := 12
		if pl.tab == tabDecisions {
			stateW = 0
		}
		line += fill.Foreground(palette.Color(stateToken(r.state))).Render(pad(widget.Cut(one(r.state), max(0, stateW-1)), stateW)) +
			fill.Foreground(palette.Color(theme.TableTextMuted)).Render(pad(widget.Cut(one(r.rest), max(0, w-first-3-second-stateW)), max(0, w-first-3-second-stateW)))
		body = append(body, line)
	}
	return body
}

func (m *model) teamBody(p *page, w int) []string {
	pl := m.platform
	t := pl.team
	var body []string
	if pl.detail == "" {
		body = append(body, m.teamTabs(p, w))
	} else if pl.detail == "assignment" {
		body = append(body, fg(theme.TextAccent, "Participants › "+one(pl.subject)))
	} else {
		body = append(body, fg(theme.TextAccent, fmt.Sprintf("Decisions › #%d", pl.event)))
	}
	summary := fmt.Sprintf("%d live max · budget %d · plan v%d", t.Limit, t.Budget, t.Version)
	if n := len(pendingDecisions(t)); n > 0 {
		summary += " · " + plural(n, "decision") + " waiting"
	}
	body = append(body, fg(theme.TextMuted, summary))
	if pl.detail == "" && (pl.tab == tabParticipants || pl.tab == tabDecisions) {
		return m.teamList(p, body, w)
	}
	lines := m.teamLines()
	start := min(pl.scroll, max(0, len(lines)-m.teamRows()))
	return append(body, lines[start:min(len(lines), start+m.teamRows())]...)
}

func (m *model) platformHint() string {
	pl := m.platform
	switch {
	case !m.online:
		return strings.TrimSpace("Reconnecting… " + m.notice)
	case m.notice != "":
		return m.notice
	case pl.problem != "":
		return pl.problem
	case !pl.loaded:
		return "Loading the team…"
	case pl.team == nil:
		return "e Enable · Esc Close"
	case pl.detail == "assignment":
		return "↑↓ Scroll · o Open · c Cancel · x End · Esc Back"
	case pl.detail == "decision":
		return "↑↓ Scroll · a Answer · Esc Back"
	case pl.tab == tabParticipants:
		return "←→ Tab · ↑↓ Select · Enter Details · o Open · d Dispatch · Esc Close"
	case pl.tab == tabDecisions:
		return "←→ Tab · ↑↓ Select · Enter Decide · Esc Close"
	}
	return "←→ Tab · ↑↓ Scroll · Esc Close"
}

func (m *model) platformButtons(p *page, y int) string {
	pl := m.platform
	live := m.online && pl.fresh && !m.changing
	line := " "
	add := func(label, name, id string, kind widget.ButtonKind, enabled bool) {
		x := lipgloss.Width(line)
		if x+lipgloss.Width(label)+3 <= m.width {
			line += p.buttonID(x, y, label, name, id, kind, !enabled) + " "
		}
	}
	back := "Close"
	if pl.detail != "" {
		back = "Back"
	}
	add(back, "team-back", "", widget.ButtonDefault, true)
	switch {
	case pl.team == nil:
		if pl.loaded {
			add("Enable delegation…", "team-enable", "", widget.ButtonAccent, live)
		}
	case pl.detail == "decision":
		add("Answer…", "team-answer", "", widget.ButtonAccent, live)
	default:
		if id := m.openTarget(); id != "" {
			add("Open", "team-open", id, widget.ButtonAccent, true)
		}
		if a, ok := pl.current(); ok {
			if cancellable(a) {
				add("Cancel assignment…", "team-cancel", a.ID, widget.ButtonDanger, live)
			}
			if id := m.participant(a); id != "" {
				add("End…", "team-end", id, widget.ButtonDanger, live)
			}
		}
		if d, ok := pl.currentDecision(); ok && pl.detail == "" {
			add("Answer…", "team-answer", strconv.Itoa(d.Number), widget.ButtonAccent, live)
		}
		if n := pl.queued(); n > 0 {
			add(fmt.Sprintf("Dispatch %d queued…", n), "team-dispatch", "", widget.ButtonDefault, live)
		}
	}
	add("Quick Access", "quick", "", widget.ButtonDefault, true)
	return strings.TrimRight(line, " ")
}

func (m *model) drawPlatform(p *page) {
	pl := m.platform
	h, w := m.height-4, m.width-4
	var body []string
	switch {
	case pl.team != nil:
		body = m.teamBody(p, w)
	case pl.loaded:
		body = m.disclosure(w)
	case pl.problem != "":
		body = []string{"", fg(theme.StateWarningText, one(pl.problem))}
	default:
		body = []string{"", "Loading the team…"}
	}
	title := "Platform · " + m.mainLabel()
	if i := m.index(m.active); i >= 0 && m.sessions[i].Main != "" {
		title += " · from " + label(m.sessions[i])
	}
	copy(p.lines, widget.BorderTitledFrame(palette, title, body, m.width, h, theme.BorderDefault))
	p.lines[h+1] = fg(theme.TextAccentAttention, widget.Cut(one(m.platformHint()), m.width))
	p.lines[h+2] = m.platformButtons(p, h+2)
	system := " Platform · Main " + pl.main
	if pl.team != nil {
		system += fmt.Sprintf(" · team v%d", pl.team.Version)
	}
	p.lines[h+3] = fg(theme.FooterMuted, widget.Cut(system, m.width))
}
