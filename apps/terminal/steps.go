package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/bluegardenproject/tracks/internal/ui/widget"
	"github.com/bluegardenproject/tracks/packages/protocol"
)

func (m *model) stepAction(a action) {
	r := m.run
	if r == nil || len(r.Progress) == 0 {
		return
	}
	find := func(id string) *protocol.RunStep {
		i := slices.IndexFunc(r.Progress, func(s protocol.RunStep) bool { return s.ID == id })
		if i < 0 {
			return nil
		}
		return &r.Progress[i]
	}
	switch a.name {
	case "step":
		if find(a.id) != nil {
			m.runStep, m.scroll = a.id, 0
		}
	case "show-step":
		m.menu = &menu{Picker: widget.NewPicker("Steps · "+r.Title, nil, -1)}
		for _, s := range r.Progress {
			m.menu.add(s.ID, s.State, "step", s.ID)
		}
	case "decision":
		if !m.decisions || r.State != "waiting" {
			return
		}
		s := find(m.runStep)
		if s == nil || s.State != "waiting" {
			m.menu = &menu{Picker: widget.NewPicker("Inspect evidence before deciding", nil, -1)}
			for _, gate := range r.Progress {
				if gate.State == "waiting" {
					m.menu.add(gate.ID, gate.Subject, "step", gate.ID)
				}
			}
			return
		}
		if r.Evidence[s.Source] == "" || s.Revision == "" || !m.online {
			m.notice = "Waiting for review evidence"
			return
		}
		m.menu = &menu{Picker: widget.NewPicker("Review "+s.Revision[:min(len(s.Revision), 10)]+" · "+s.ID, nil, -1)}
		m.menu.add("Back", "", "cancel", "")
		m.menu.add("Accept this report", "No merge", "approve", s.ID)
		m.menu.add("Reject and stop", "", "reject", s.ID)
	case "approve", "reject":
		s := find(a.id)
		if !m.online || !m.decisions || s == nil || s.ID != m.runStep || r.State != "waiting" || s.State != "waiting" || s.Revision == "" || r.Evidence[s.Source] == "" {
			return
		}
		m.saveSetting(protocol.Request{Op: "decide_run", ID: r.ID, Step: s.ID, Revision: s.Revision, Decision: a.name})
	}
}

func (m *model) progressLines(lines []string) []string {
	r := m.run
	if m.runStep != "" {
		for _, s := range r.Progress {
			if s.ID != m.runStep {
				continue
			}
			lines = []string{s.ID + " · " + s.State, s.Uses, s.Subject}
			if s.Revision != "" {
				lines = append(lines, "Revision "+s.Revision)
			}
			if len(s.Needs) > 0 {
				lines = append(lines, "After "+strings.Join(s.Needs, ", "))
			}
			if s.Source != "" {
				lines = append(lines, "From "+s.Source)
			}
			for i, a := range s.Attempts {
				text := fmt.Sprintf("Attempt %d · %s · %s", i+1, time.UnixMilli(a.Started).Format("15:04:05"), a.State)
				if a.Ended != 0 {
					text += fmt.Sprintf(" · %d ms", a.Ended-a.Started)
				}
				if a.Error != "" {
					text += " · " + a.Error
				}
				lines = append(lines, text)
			}
			source := s.ID
			if r.Evidence[source] == "" {
				source = s.Source
			}
			if report := r.Evidence[source]; report != "" {
				lines = append(lines, "", "Review evidence · "+source, report)
			}
			return lines
		}
	}
	if r.Revision != "" {
		lines = append(lines, "Revision "+r.Revision)
	}
	if r.State == "waiting" {
		lines = append(lines, "Review the evidence before accepting each report.")
	}
	for i, s := range r.Progress {
		title := s.Uses
		if i < len(r.Steps) {
			title = r.Steps[i]
		}
		line := fmt.Sprintf("%d. %s · %s · %s", i+1, title, s.State, s.ID)
		if len(s.Attempts) > 1 {
			line += fmt.Sprintf(" · %d attempts", len(s.Attempts))
		}
		lines = append(lines, line)
	}
	if r.Report != "" {
		lines = append(lines, "", r.Report)
	}
	for _, s := range r.Progress {
		if report := r.Evidence[s.ID]; report != "" && report != r.Report {
			lines = append(lines, "", s.ID+" · "+s.Subject, "Revision "+s.Revision, report)
		}
	}
	return lines
}
