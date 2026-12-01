package relaystation

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/bluegardenproject/tracks/internal/mergeplan"
	"github.com/bluegardenproject/tracks/internal/theme"
	"github.com/bluegardenproject/tracks/internal/ui/widget"
)

// PlansKeys are the merge plans panel's keys, for the hint row.
var PlansKeys = []widget.KeyHelp{
	{Key: "Enter/c", Help: "cancel plan"}, {Key: "[/]", Help: "switch"}, {Key: "Tab", Help: "relay"}, {Key: "Esc/q", Help: "close"},
}

type planCancelledMsg struct{ err error }

// plansPanel holds the track's active merge plans, shown between the
// inbox and the relay.
type plansPanel struct {
	plans      []mergeplan.Plan
	current    int
	focused    bool
	cancelling bool
	notice     string
}

func (p plansPanel) shown() (mergeplan.Plan, bool) {
	if p.current < 0 || p.current >= len(p.plans) {
		return mergeplan.Plan{}, false
	}
	return p.plans[p.current], true
}

func (m Model) loadPlans(all []mergeplan.Plan) Model {
	var active []mergeplan.Plan
	for _, p := range all {
		if p.State.Active() {
			active = append(active, p)
		}
	}
	pp := &m.plans
	was, had := pp.shown()
	pp.plans = active
	pp.current = slices.IndexFunc(active, func(p mergeplan.Plan) bool { return had && p.ID == was.ID })
	if pp.current < 0 {
		pp.current = 0
		pp.notice = ""
	}
	if len(active) == 0 {
		pp.focused = false
	}
	m.top = min(m.top, m.maxTop())
	return m
}

func (m Model) plansKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	pp := &m.plans
	switch msg.String() {
	case "esc", "q", "ctrl+c":
		return m, tea.Quit
	case "tab":
		pp.focused = false
	case "shift+tab":
		pp.focused = false
		if len(m.inbox.decisions) > 0 {
			m.inbox.focused = true
		}
	case "[", "left", "h":
		if pp.current > 0 {
			pp.current--
			pp.notice = ""
		}
	case "]", "right", "l":
		if pp.current+1 < len(pp.plans) {
			pp.current++
			pp.notice = ""
		}
	case "enter", "c":
		return m.cancelShownPlan()
	}
	m.top = min(m.top, m.maxTop())
	return m, nil
}

func (m Model) cancelShownPlan() (tea.Model, tea.Cmd) {
	pp := &m.plans
	p, ok := pp.shown()
	if !ok || pp.cancelling || m.acts.CancelPlan == nil {
		return m, nil
	}
	pp.cancelling, pp.notice = true, ""
	cancel, id := m.acts.CancelPlan, p.ID
	return m, func() tea.Msg { return planCancelledMsg{cancel(id)} }
}

func (m Model) planCancelled(msg planCancelledMsg) Model {
	m.plans.cancelling = false
	if msg.err != nil {
		m.plans.notice = msg.err.Error()
		return m
	}
	m.plans.notice = ""
	return m
}

type plansDrawn struct {
	lines                   []string
	cancelRow, startX, endX int
}

// plansMost is the most body lines the merge plans frame may take so
// the relay frame always keeps at least minRelayRows and an open
// decision inbox keeps room for its header, buttons and reply row.
func (m Model) plansMost() int {
	avail := m.height - 1 - 2 - (minRelayRows + 2)
	if len(m.inbox.decisions) > 0 {
		avail = min(avail-10, max(3, m.height/4))
	}
	return max(1, avail)
}

func (m Model) plansHeight() int {
	if len(m.plans.plans) == 0 || m.err != "" {
		return 0
	}
	return len(m.drawPlans().lines) + 2
}

func (m Model) drawPlans() plansDrawn {
	pp := m.plans
	p, ok := pp.shown()
	if !ok {
		return plansDrawn{}
	}
	width := max(1, m.width-4-len(indent))
	head := m.fg(theme.TextDefault).Bold(true).Render(fmt.Sprintf("Plan #%d", p.ID)) +
		" " + widget.Badge(m.palette, mergeplan.PlanStatus(p))
	btn := widget.NewButton("Cancel plan", widget.ButtonDefault)
	btn.Hover = pp.focused
	if btn.Hover {
		btn.Kind = widget.ButtonDanger
	}
	btnText, _ := widget.ButtonRow(m.palette, btn)

	var lines []string
	out := plansDrawn{cancelRow: -1}
	headW := lipgloss.Width(head)
	btnW := btn.Width()
	if headW+2+btnW <= width {
		gap := strings.Repeat(" ", width-headW-btnW)
		lines = append(lines, indent+head+gap+btnText)
		out.cancelRow = 0
		out.startX = len(indent) + width - btnW
		out.endX = out.startX + btnW
	} else {
		lines = append(lines, indent+head)
		lines = append(lines, indent+btnText)
		out.cancelRow = 1
		out.startX = len(indent)
		out.endX = len(indent) + btnW
	}

	var foot []string
	switch {
	case pp.cancelling:
		foot = append(foot, indent+m.fg(theme.TextMuted).Render("Cancelling plan…"))
	case pp.notice != "":
		foot = append(foot, indent+m.fg(theme.StateDangerText).Render(fit(clean(pp.notice), width)))
	}

	itemRoom := max(0, m.plansMost()-len(lines)-len(foot))
	shown := p.Items
	hidden := 0
	if len(shown) > itemRoom {
		if itemRoom <= 1 {
			hidden = len(shown)
			shown = nil
		} else {
			hidden = len(shown) - (itemRoom - 1)
			shown = shown[:itemRoom-1]
		}
	}

	for i, it := range shown {
		sha := mergeplan.ShortSHA(it.SHA)
		badge := widget.Badge(m.palette, mergeplan.ItemStatus(it))
		suffixW := 2 + lipgloss.Width(sha) + 2 + lipgloss.Width(badge)
		pr := fit(fmt.Sprintf("%d. %s#%d", i+1, clean(it.Repo), it.Number), max(1, width-suffixW))
		row := m.fg(theme.TextDefault).Render(pr) + "  " + m.fg(theme.TextFaint).Render(sha) + "  " + badge
		if it.Reason != "" {
			if rem := width - lipgloss.Width(row) - 1; rem > 2 {
				tok := theme.TextMuted
				if it.State == mergeplan.ItemStopped {
					tok = theme.StateDangerText
				}
				row += " " + m.fg(tok).Render(fit("— "+clean(it.Reason), rem))
			}
		}
		lines = append(lines, indent+row)
	}
	if hidden > 0 {
		lines = append(lines, indent+m.fg(theme.TextFaint).Render(fmt.Sprintf("… %d more PRs", hidden)))
	}
	lines = append(lines, foot...)
	out.lines = lines[:min(len(lines), m.plansMost())]
	return out
}

func (m Model) plansTitle() string {
	p, _ := m.plans.shown()
	title := fmt.Sprintf("Merge plans · #%d", p.ID)
	if n := len(m.plans.plans); n > 1 {
		title += fmt.Sprintf(" · %d of %d · [ ] switch", m.plans.current+1, n)
	}
	return title
}

func (m Model) plansFrame() []string {
	border := theme.BorderAccent
	if m.plans.focused {
		border = theme.BorderFocus
	}
	drawn := m.drawPlans()
	return widget.BorderTitledFrame(m.palette, m.plansTitle(), drawn.lines, m.width, len(drawn.lines)+2, border)
}

// plansClick reports whether x, y hit the Cancel plan button in the
// merge plans frame.
func (m Model) plansClick(x, y int) bool {
	h := m.plansHeight()
	if h == 0 || m.err != "" {
		return false
	}
	top := m.inboxHeight()
	if y < top+1 || y >= top+h-1 {
		return false
	}
	drawn := m.drawPlans()
	row, col := y-top-1, x-2
	return row == drawn.cancelRow && col >= drawn.startX && col < drawn.endX
}
