package main

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/bluegardenproject/tracks/internal/termtext"
	"github.com/bluegardenproject/tracks/internal/theme"
	"github.com/bluegardenproject/tracks/internal/ui/widget"
	"github.com/bluegardenproject/tracks/packages/protocol"
	"github.com/charmbracelet/x/ansi"
)

func supportsWorkflows(ops []string) bool {
	for _, op := range []string{"grant_workflow", "revoke_workflow", "start_workflow", "get_run", "cancel_run", "forget_run"} {
		if !slices.Contains(ops, op) {
			return false
		}
	}
	return true
}

func (m *model) workflowForm(grant string) {
	st := m.currentStation()
	for _, a := range st.Actions {
		if !m.online || !m.workflows || a.Grant != grant || st.Agent.Engine != a.Engine {
			continue
		}
		inputs := a.Inputs
		if len(inputs) == 0 && a.Input != "" {
			inputs = map[string]protocol.PluginInput{a.Input: {Type: "url", Description: a.Label}}
		}
		m.drag = false
		m.settings = &settingsPage{stationID: st.ID, launch: &a, fields: newWorkflowFields(inputs), editor: &settingEditor{
			title: a.Title + " · " + st.Name,
			req:   protocol.Request{Op: "start_workflow", Name: a.ID, Grant: grant, StationID: st.ID, Digest: a.Digest},
		}}
		return
	}
	m.notice = "Workflow no longer available"
}

type dashboardEntry struct {
	id, name, status string
	color            theme.Token
}

func (m *model) entries() ([]dashboardEntry, int, int) {
	sessions, _ := m.visible()
	var entries []dashboardEntry
	for _, s := range sessions {
		status, token := state(s), statusColor(s)
		if s.Decisions > 0 {
			status, token = status+" · "+plural(s.Decisions, "decision"), theme.StateWarningText
		}
		entries = append(entries, dashboardEntry{s.ID, m.sessionLabel(s), status, token})
	}
	for _, r := range m.runs {
		if m.active != "" {
			break
		}
		if m.stationID != "" && r.StationID != m.stationID {
			continue
		}
		name := r.Title
		if m.stationID == "" && m.config != nil && len(m.config.Stations) > 1 {
			st, _ := m.config.Station(r.StationID)
			name = st.Name + " / " + name
		}
		token := theme.StateWarningText
		switch r.State {
		case "completed":
			token = theme.StateSuccessText
		case "running":
			token = theme.StateInfoText
		}
		entries = append(entries, dashboardEntry{r.ID, name, r.State + " · " + r.Subject, token})
	}
	selected := m.root(m.selected)
	return entries, slices.IndexFunc(entries, func(e dashboardEntry) bool { return e.id == selected }), len(sessions)
}

func (m *model) syncRuns(runs []protocol.Run) {
	m.runs = runs
	if m.run == nil {
		return
	}
	for _, r := range runs {
		if r.ID == m.run.ID {
			if m.run.State != r.State || !reflect.DeepEqual(m.run.Progress, r.Progress) {
				if m.run.State != r.State || r.State == "waiting" {
					m.menu = nil
				}
				m.run = &r
				m.pending = append(m.pending, protocol.Request{Op: "get_run", ID: r.ID})
			}
			return
		}
	}
	m.open("")
	m.notice = "Workflow run no longer available"
}

func (m *model) runAction(a action) {
	switch a.name {
	case "run":
		for _, r := range m.runs {
			if r.ID == a.id && m.online {
				m.open("")
				m.run, m.selected = &r, r.ID
				m.pending = append(m.pending, protocol.Request{Op: "get_run", ID: r.ID})
				return
			}
		}
	case "back-run":
		if m.runStep != "" {
			m.runStep, m.scroll = "", 0
			return
		}
		m.open("")
	case "decision", "show-step", "step", "approve", "reject":
		m.stepAction(a)
	case "manage-run":
		title, label, op := "Remove this run?", "Remove local report", "forget_run"
		if m.run.State == "running" || m.run.State == "waiting" {
			title, label, op = "Stop this run?", "Cancel workflow", "cancel_run"
		}
		m.menu = &menu{Picker: widget.NewPicker(title, nil, -1)}
		m.menu.add("Back", "", "cancel", "")
		m.menu.add(label, "", op, m.run.ID)
	case "cancel_run", "forget_run":
		m.saveSetting(protocol.Request{Op: a.name, ID: a.id})
	}
}

func (m *model) runLines() []string {
	r := m.run
	st, _ := m.config.Station(r.StationID)
	lines := []string{st.Name + " · " + r.Workflow + " · " + time.Unix(r.Started, 0).Format("02 Jan 15:04"),
		r.Subject, agentLabel(r.Agent)}
	if len(r.Progress) > 0 {
		lines = m.progressLines(lines)
		return strings.Split(ansi.Hardwrap(strings.ReplaceAll(termtext.Multiline(strings.Join(lines, "\n")), "\t", "    "), m.width-4, true), "\n")
	}
	if r.Revision != "" {
		lines = append(lines, "Revision "+r.Revision)
	}
	for i, title := range r.Steps {
		status := "pending"
		if i+1 < r.Current || r.State == "completed" {
			status = "done"
		} else if i+1 == r.Current {
			status = r.State
		}
		lines = append(lines, fmt.Sprintf("%d. %s · %s", i+1, title, status))
	}
	if r.Report != "" {
		lines = append(lines, "", r.Report)
	}
	text := termtext.Multiline(strings.Join(lines, "\n"))
	return strings.Split(ansi.Hardwrap(strings.ReplaceAll(text, "\t", "    "), m.width-4, true), "\n")
}

func (m *model) scrollRun(delta int) {
	m.scroll = min(max(0, len(m.runLines())-(m.height-6)), max(0, m.scroll+delta))
}

func (m *model) drawRun(p *page) {
	h := m.height - 4
	lines := m.runLines()
	start := min(m.scroll, max(0, len(lines)-(h-2)))
	title := m.run.Title + " · " + m.run.State
	copy(p.lines, widget.BorderTitledFrame(palette, title, lines[start:min(len(lines), start+h-2)], m.width, h, theme.BorderDefault))
	hint := "↑↓ Scroll · Esc Back · x Manage"
	if len(m.run.Progress) > 0 {
		hint = "Enter Steps · ↑↓ Scroll · Esc Back · x Manage"
		if m.run.State == "waiting" && m.decisions {
			hint = "d Decide · " + hint
		}
	}
	if !m.online {
		hint = "Reconnecting…"
	} else if m.notice != "" {
		hint = m.notice
	}
	label := "Remove…"
	if m.run.State == "running" || m.run.State == "waiting" {
		label = "Cancel…"
	}
	p.lines[h+1] = fg(theme.TextAccentAttention, widget.Cut(termtext.SingleLine(hint), m.width))
	p.lines[h+2] = " " + p.button(1, h+2, "Back", "back-run", widget.ButtonDefault) + "  " + p.button(9, h+2, label, "manage-run", widget.ButtonDanger)
	if len(m.run.Progress) > 0 {
		p.lines[h+2] += " " + p.button(19, h+2, "Steps", "show-step", widget.ButtonDefault)
		if m.run.State == "waiting" && m.decisions {
			p.lines[h+2] += " " + p.button(27, h+2, "Decide", "decision", widget.ButtonAccent)
		}
	}
	p.lines[h+3] = fg(theme.FooterMuted, widget.Cut(" Workflow · "+m.run.ID, m.width))
}
