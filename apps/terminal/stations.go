package main

import (
	"slices"

	"github.com/bluegardenproject/tracks/internal/ui/widget"
	"github.com/bluegardenproject/tracks/packages/protocol"
)

func (m *model) currentStation() protocol.Station {
	id := m.stationID
	if i := m.index(m.active); i >= 0 {
		id = m.sessions[i].StationID
	}
	st, _ := m.config.Station(id)
	return st
}

func (m *model) stationTitle() string {
	if m.stationID != "" {
		if st, ok := m.config.Station(m.stationID); ok {
			return st.Name
		}
	}
	return "Grand Central"
}

func (m *model) sessionLabel(s protocol.Session) string {
	name := label(s)
	if m.stationID == "" && m.config != nil && len(m.config.Stations) > 1 {
		if st, ok := m.config.Station(s.StationID); ok {
			return st.Name + " / " + name
		}
	}
	return name
}

// root is the session a participant belongs to; any other ID is its own root.
func (m *model) root(id string) string {
	if i := m.index(id); i >= 0 && m.sessions[i].Main != "" {
		return m.sessions[i].Main
	}
	return id
}

// visible lists the work to choose from: participants stay inside their
// Main's Platform instead of becoming siblings.
func (m *model) visible() ([]protocol.Session, int) {
	sessions := make([]protocol.Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		if s.Main == "" && (m.stationID == "" || s.StationID == m.stationID) {
			sessions = append(sessions, s)
		}
	}
	selected := m.root(m.selected)
	return sessions, slices.IndexFunc(sessions, func(s protocol.Session) bool { return s.ID == selected })
}

func (m *model) selectStation(id string) {
	if id != "" {
		if _, ok := m.config.Station(id); !ok {
			m.notice = "Station no longer available"
			return
		}
	}
	m.stationID = id
	m.open("")
	m.move(0)
}

func (m *model) pickStation() {
	if m.config == nil {
		return
	}
	p := &menu{Picker: widget.NewPicker("Switch Station", nil, -1)}
	p.Filter = true
	p.add("Grand Central", "All", "station", "")
	for _, st := range m.config.Stations {
		p.add(st.Name, st.Agent.Engine, "station", st.ID)
	}
	m.menu = p
}

func (p *menu) add(label, detail, name, id string) {
	p.Items = append(p.Items, widget.PickerItem{Label: label, Detail: detail})
	p.actions = append(p.actions, action{name, id})
}
