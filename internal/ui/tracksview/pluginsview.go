package tracksview

import (
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/bluegardenproject/tracks/internal/theme"
	"github.com/bluegardenproject/tracks/internal/ui/widget"
)

var addPluginButton = widget.NewButton("+ Add", widget.ButtonDefault)

const (
	pluginListMin = 28
	pluginGap     = 2
)

type pluginPanes struct {
	list, detail     bool
	listX, listW     int
	detailX, detailW int
}

func (m Model) pluginPanes() pluginPanes {
	total := max(0, m.width-2*stationLeft)
	list := total * 2 / 5
	detail := total - list - pluginGap
	switch {
	case list >= pluginListMin && detail >= detailsMin:
		return pluginPanes{true, true, stationLeft, list, stationLeft + list + pluginGap, detail}
	case m.plugins.editing || m.plugins.pendingAdd != nil || m.plugins.pendingUpdate != nil:
		return pluginPanes{detail: true, detailX: stationLeft, detailW: total}
	}
	return pluginPanes{list: true, listX: stationLeft, listW: total}
}

func (m Model) pluginInputWidth() int {
	pp := m.pluginPanes()
	w := pp.detailW
	if !pp.detail {
		w = max(0, m.width-2*stationLeft)
	}
	return max(4, w-4-2)
}

func (m Model) pluginRowsTop() int { return m.contentTop() + 2 }
func (m Model) pluginRows() int    { return max(0, (m.contentHeight()-2)/2) }

func (m Model) onPluginDetail(x int) bool {
	pp := m.pluginPanes()
	return pp.detail && x >= pp.detailX && x < pp.detailX+pp.detailW
}

func (m Model) scrollPluginDetailBy(step int) Model {
	pp := m.pluginPanes()
	if !pp.detail {
		return m
	}
	body, _ := m.pluginDetailBody(pp.detailW-4, m.contentHeight()-2)
	maxOff := max(0, len(body)-(m.contentHeight()-2))
	m.plugins.detailOffset = max(0, min(maxOff, m.plugins.detailOffset+step))
	return m
}

// scrollPluginDetail keeps the focused control in view inside the
// detail pane.
func (m Model) scrollPluginDetail() Model {
	pp := m.pluginPanes()
	if !pp.detail || !m.plugins.editing {
		return m
	}
	viewH := max(1, m.contentHeight()-2)
	body, hits := m.pluginDetailBody(pp.detailW-4, viewH)
	maxOff := max(0, len(body)-viewH)
	m.plugins.detailOffset = max(0, min(maxOff, m.plugins.detailOffset))
	for _, h := range hits {
		if h.control == m.plugins.form.focus {
			if h.row < m.plugins.detailOffset {
				m.plugins.detailOffset = h.row
			} else if h.row >= m.plugins.detailOffset+viewH {
				m.plugins.detailOffset = min(maxOff, h.row-viewH+1)
			}
			break
		}
	}
	return m
}

func (m Model) pluginsView(width, height int) []string {
	switch {
	case m.pluginsErr != nil:
		return m.message(width, height, m.fg(theme.StateDangerText).Render("Couldn't open the database: "+m.pluginsErr.Error()))
	case m.pluginSource == nil:
		return m.message(width, height, m.fg(theme.TextMuted).Render("No database."))
	case m.plugins.err != nil:
		return m.message(width, height, m.fg(theme.StateDangerText).Render("Couldn't read the plugins: "+m.plugins.err.Error()))
	}
	pp := m.pluginPanes()
	var left, right []string
	if pp.list {
		left = m.pluginList(pp.listW, height)
		for len(left) < height {
			left = append(left, "")
		}
		for i := range left {
			left[i] = pad(left[i], pp.listW)
		}
	}
	if pp.detail {
		color := theme.BorderDefault
		if m.plugins.editing || m.plugins.pendingAdd != nil || m.plugins.pendingUpdate != nil {
			color = theme.BorderAccent
		}
		title := m.pluginDetailTitle()
		body, _ := m.pluginDetailBody(pp.detailW-4, height-2)
		off := min(m.plugins.detailOffset, max(0, len(body)-(height-2)))
		right = m.frame(title, color, body[off:], pp.detailW, height)
	}
	margin := strings.Repeat(" ", stationLeft)
	lines := make([]string, height)
	for i := range lines {
		line := margin
		if left != nil {
			line += left[i]
		}
		if left != nil && right != nil {
			line += strings.Repeat(" ", pluginGap)
		}
		if right != nil {
			line += right[i]
		}
		lines[i] = pad(line, width)
	}
	return lines
}

func (m Model) pluginDetailTitle() string {
	p := m.plugins
	switch {
	case p.pendingAdd != nil:
		return "Approve " + p.pendingAdd.Proposal.Manifest.Name
	case p.pendingUpdate != nil:
		return "Update " + p.pendingUpdate.Change.Name
	case p.selected < 0 || p.selected >= len(p.entries):
		return "Add plugin"
	default:
		return p.entries[p.selected].Name
	}
}

func (m Model) pluginList(width, height int) []string {
	p := m.plugins
	btn := addPluginButton
	btn.Hover = p.hoverAdd
	view := btn.View(m.palette)
	if p.selected == -1 {
		view = lipgloss.NewStyle().Background(m.palette.Color(theme.TableBgSelected)).
			Foreground(m.palette.Color(theme.TableTextDefault)).Bold(true).Render(" " + btn.Label + " ")
	}
	lines := []string{view, ""}
	if len(p.entries) == 0 {
		return append(lines, m.fg(theme.TextFaint).Render("No plugins yet. Add one with + Add."))
	}
	visible := max(0, (height-2)/2)
	end := min(len(p.entries), p.offset+visible)
	plain := lipgloss.NewStyle()
	for i := p.offset; i < end; i++ {
		e := p.entries[i]
		fill := plain
		switch i {
		case p.selected:
			fill = fill.Background(m.palette.Color(theme.TableBgSelected))
		case p.hover:
			fill = fill.Background(m.palette.Color(theme.TableBgHighlight))
		}
		nameStyle := fill.Foreground(m.palette.Color(theme.TableTextDefault)).Bold(i == p.selected)
		mutedStyle := fill.Foreground(m.palette.Color(theme.TableTextMuted))
		faintStyle := fill.Foreground(m.palette.Color(theme.TableTextFaint))

		ver := shortCommit(e.Pinned)
		if e.Local {
			ver = "local"
		}
		statusWord, statusStyle := "enabled", fill.Foreground(m.palette.Color(theme.StateSuccessText))
		if !e.Enabled {
			statusWord, statusStyle = "disabled", faintStyle
		}
		missing, _, _, _ := m.missingMCPs(e)
		warnSuffix := ""
		warnW := 0
		if len(missing) > 0 {
			warnSuffix = fill.Render("  ") + fill.Foreground(m.palette.Color(theme.StateWarningText)).Render("⚠")
			warnW = 3
		}
		metaW := lipgloss.Width(ver) + 2 + lipgloss.Width(statusWord) + warnW
		nameMax := max(4, width-metaW-2)
		top := nameStyle.Render(cut(e.Name, nameMax)) +
			fill.Render("  ") + mutedStyle.Render(ver) +
			fill.Render("  ") + statusStyle.Render(statusWord) +
			warnSuffix
		if padW := width - lipgloss.Width(top); padW > 0 {
			top += fill.Render(strings.Repeat(" ", padW))
		}

		subText := e.Approval.Summary()
		if e.Local {
			folder := shortenHome(e.Source)
			if subText != "" {
				subText += " · " + folder
			} else {
				subText = folder
			}
		}
		sub := fill.Render("  ") + mutedStyle.Render(cut(subText, max(1, width-2)))
		if padW := width - lipgloss.Width(sub); padW > 0 {
			sub += fill.Render(strings.Repeat(" ", padW))
		}
		lines = append(lines, top, sub)
	}
	return lines
}

type pluginHit struct {
	control     pluginControl
	row, col, w int
}

func (m Model) pluginRowAt(x, y int) (int, bool) {
	pp := m.pluginPanes()
	if !pp.list || x < pp.listX || x >= pp.listX+pp.listW || y < m.pluginRowsTop() {
		return 0, false
	}
	rel := y - m.pluginRowsTop()
	if rel >= m.pluginRows()*2 {
		return 0, false
	}
	row := rel/2 + m.plugins.offset
	if row < 0 || row >= len(m.plugins.entries) {
		return 0, false
	}
	return row, true
}

func (m Model) onAddPlugin(x, y int) bool {
	pp := m.pluginPanes()
	return pp.list && y == m.contentTop() && x >= pp.listX && x < pp.listX+addPluginButton.Width()
}

func (m Model) pluginControlAt(x, y int) (pluginControl, bool) {
	pp := m.pluginPanes()
	if !pp.detail {
		return pctlNone, false
	}
	body, hits := m.pluginDetailBody(pp.detailW-4, m.contentHeight()-2)
	off := min(m.plugins.detailOffset, max(0, len(body)-(m.contentHeight()-2)))
	top := m.contentTop() + 1 - off
	for _, h := range hits {
		if h.row < off || h.row-off >= m.contentHeight()-2 {
			continue
		}
		if y == top+h.row && x >= pp.detailX+2+h.col && x < pp.detailX+2+h.col+h.w {
			return h.control, true
		}
	}
	return pctlNone, false
}

func (m Model) pluginClick(x, y int) (Model, tea.Cmd) {
	if m.plugins.busy {
		return m, nil
	}
	m.plugins.notice = notice{}
	if m.onAddPlugin(x, y) {
		return m.pluginRequest(pluginLeave{kind: leaveNew})
	}
	if row, ok := m.pluginRowAt(x, y); ok {
		if row == m.plugins.selected && !m.plugins.editing && m.plugins.pendingAdd == nil && m.plugins.pendingUpdate == nil {
			return m, nil
		}
		return m.pluginRequest(pluginLeave{kind: leaveRow, row: row})
	}
	if ctl, ok := m.pluginControlAt(x, y); ok {
		m.plugins.editing = true
		cmd := m.plugins.form.setFocus(ctl)
		if m.plugins.form.input(ctl) != nil {
			return m.scrollPluginDetail(), cmd
		}
		next, pressCmd := m.pressPluginControl(ctl)
		return next.scrollPluginDetail(), tea.Batch(cmd, pressCmd)
	}
	return m, nil
}

func (m Model) pluginHover(x, y int) Model {
	if row, ok := m.pluginRowAt(x, y); ok {
		m.plugins.hover = row
	}
	m.plugins.hoverAdd = m.onAddPlugin(x, y)
	if ctl, ok := m.pluginControlAt(x, y); ok {
		m.plugins.hoverControl = ctl
	}
	return m
}

// withConfirm draws the open confirm popup centered over content.
func (m Model) withConfirm(content string) string {
	if m.plugins.confirm == nil {
		return content
	}
	x, y, _, _ := m.confirmBox()
	box := m.plugins.confirm.model.View().Content
	if box == "" {
		return content
	}
	return lipgloss.NewCompositor(lipgloss.NewLayer(content), lipgloss.NewLayer(box).X(x).Y(y).Z(1)).Render()
}

func shortCommit(c string) string {
	if len(c) > 7 {
		return c[:7]
	}
	return c
}

func shortenHome(p string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if rest, ok := strings.CutPrefix(p, home); ok && (rest == "" || rest[0] == '/') {
			return "~" + rest
		}
	}
	return p
}
