package main

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/bluegardenproject/tracks/packages/protocol"
	"github.com/charmbracelet/x/ansi"
)

func withStations() *model {
	m := attached()
	m.tracks, m.busy = true, true
	m.config = &protocol.Settings{Stations: []protocol.Station{
		{ID: protocol.DefaultStation, Name: "Default", Agent: protocol.Agent{Engine: "claude"}},
		{ID: "a", Name: "Alpha", Agent: protocol.Agent{Engine: "cursor", Model: "tiny"}, Repositories: []string{"/first", "/second"}},
	}}
	m.sessions[0].StationID = "a"
	m.sessions = append(m.sessions, protocol.Session{ID: "other-session", StationID: protocol.DefaultStation})
	return m
}

func TestStationNavigation(t *testing.T) {
	m := withStations()
	m.act(action{name: "home"})
	raw := ansi.Strip(m.View().Content)
	if strings.Contains(raw, "Fast Tracks") || !strings.Contains(raw, "Alpha / ") || !strings.Contains(raw, "Default / other-session") {
		t.Fatal(raw)
	}
	m.quick()
	for _, a := range m.menu.actions {
		if a.name == "open" || a.id != "" {
			t.Fatalf("session in Quick Access: %+v", a)
		}
	}
	m.selectStation("a")
	m.move(1)
	if m.selected != m.sessions[0].ID || strings.Contains(m.View().Content, "other-session") {
		t.Fatal("escaped selected Station")
	}
	m.key(tea.KeyPressMsg{Code: 'n'})
	if len(m.pending) != 1 || m.pending[0].StationID != "a" {
		t.Fatalf("wrong shell Station: %+v", m.pending)
	}
}

func TestHomeFromEmptyStation(t *testing.T) {
	m := withStations()
	m.config.Stations = append(m.config.Stations, protocol.Station{ID: "empty", Name: "Empty"})
	m.selectStation("empty")
	m.act(action{name: "home"})
	m.key(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.active != m.sessions[0].ID {
		t.Fatal("Home did not restore selection before the next poll")
	}
}

func TestSettingsOwnInput(t *testing.T) {
	m := withStations()
	m.width, m.height = 36, 10
	m.key(tea.KeyPressMsg{Code: 'b', Mod: tea.ModCtrl})
	m.key(tea.KeyPressMsg{Code: ','})
	for range 3 {
		view := m.View()
		if view.Cursor != nil || lipgloss.Width(view.Content) > m.width || !strings.Contains(ansi.Strip(view.Content), "Settings · Alpha") {
			t.Fatalf("narrow Settings: %s", view.Content)
		}
		m.Update(tea.PasteMsg{Content: "never sent"})
		m.key(tea.KeyPressMsg{Code: tea.KeyTab})
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m.Update(tea.PasteMsg{Content: "Beta"})
	m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: 12, Y: 8})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(m.pending) != 1 || m.pending[0].Op != "create_station" || m.pending[0].Name != "Beta" {
		t.Fatalf("settings writes: %+v", m.pending)
	}
	m.receive(result{req: m.pending[0], err: errors.New("lost")}, time.Now())
	if m.settings != nil || m.changing || len(m.pending) > 0 || m.attached {
		t.Fatal("retained an uncertain edit")
	}
}

func TestStationTrackForm(t *testing.T) {
	m := withStations()
	m.newTrack()
	x, y, _ := m.formBox()
	m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x + 4, Y: y + 2})
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(m.pending) != 1 {
		t.Fatal(m.pending)
	}
	req := m.pending[0]
	if req.StationID != "a" || req.Engine != "cursor" || req.Model != "tiny" || req.Repository != "/second" || req.Dir != "" {
		t.Fatalf("wrong Track: %+v", req)
	}
}
