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

func TestPluginsTab(t *testing.T) {
	m := withStations()
	m.showSettings()
	if strings.Contains(ansi.Strip(m.View().Content), "Plugins") {
		t.Fatal("offered installation on an older Core")
	}
	m.plugins = true
	m.settingsKey("shift+tab")
	for _, w := range []int{36, 44, 50, 80, 128} {
		m.width, m.height = w, 10
		view := m.View()
		if lipgloss.Width(view.Content) > w || !strings.Contains(ansi.Strip(view.Content), "Plugins") || !strings.Contains(ansi.Strip(view.Content), "Install local plugin") {
			t.Fatalf("width %d: %s", w, view.Content)
		}
	}
	m.settingsKey("enter")
	m.Update(tea.PasteMsg{Content: "/path with spaces"})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(m.pending) != 1 || m.pending[0].Op != "inspect_plugin" || m.pending[0].Dir != "/path with spaces" {
		t.Fatalf("inspection: %+v", m.pending)
	}
	req := m.pending[0]
	m.pending = nil
	ref := protocol.PluginRef{Name: "logs", Version: "1.0.0", Digest: "checked"}
	m.receive(result{req: req, Reply: protocol.Reply{Plugin: &protocol.Plugin{PluginRef: ref}}}, time.Now())
	m.settingsKey("enter")
	if len(m.pending) != 0 {
		t.Fatal("repeat Enter installed without selecting Install")
	}
	m.settingsKey("down")
	m.settingsKey("enter")
	if len(m.pending) != 1 || m.pending[0].Op != "install_plugin" || m.pending[0].Digest != ref.Digest || m.pending[0].Dir != req.Dir || m.pending[0].StationID != "" {
		t.Fatalf("installation: %+v", m.pending)
	}
	m.receive(result{req: m.pending[0], err: errors.New("lost")}, time.Now())
	if m.settings != nil || len(m.pending) != 0 || m.changing {
		t.Fatal("retained unacknowledged install")
	}
}

func TestPluginRemovalConfirmation(t *testing.T) {
	m := withStations()
	m.plugins = true
	m.showSettings()
	m.settingsKey("shift+tab")
	ref := protocol.PluginRef{Name: "logs", Version: "1.0.0", Digest: "one"}
	m.config.Plugins = []protocol.PluginRef{ref}
	m.settings.plugin = &protocol.Plugin{PluginRef: ref}
	m.settingsKey("down")
	m.settingsKey("down")
	m.settingsKey("enter")
	if m.menu == nil || !strings.Contains(m.menu.Title, "Remove logs") {
		t.Fatal("missing removal confirmation")
	}
	m.key(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.menu != nil || len(m.pending) != 0 {
		t.Fatal("Enter did not cancel removal by default")
	}
	m.settingsKey("enter")
	m.config.Plugins[0].Digest = "two"
	m.receive(result{req: protocol.Request{Op: "list"}, Reply: protocol.Reply{Settings: m.config, Sessions: m.sessions}}, time.Now())
	if m.menu != nil || m.settings.plugin != nil || len(m.pending) != 0 {
		t.Fatal("stale confirmation after replacement")
	}
}
