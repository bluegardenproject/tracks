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

func TestGitPluginSettings(t *testing.T) {
	m := withStations()
	m.plugins, m.gitPlugins = true, true
	m.showSettings()
	m.settingsKey("shift+tab")
	click := func(actionName string) {
		t.Helper()
		for _, h := range m.draw().hits {
			if h.name == actionName {
				m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: h.x, Y: h.y})
				return
			}
		}
		t.Fatalf("missing %s: %s", actionName, ansi.Strip(m.View().Content))
	}
	next := func(op string) protocol.Request {
		t.Helper()
		if len(m.pending) != 1 || m.pending[0].Op != op {
			t.Fatalf("wanted %s, got %+v", op, m.pending)
		}
		req := m.pending[0]
		m.pending = nil
		return req
	}
	receive := func(req protocol.Request, p *protocol.Plugin) {
		m.receive(result{req: req, Reply: protocol.Reply{Plugin: p}}, time.Now())
		m.busy = true
	}
	old := &protocol.Plugin{PluginRef: protocol.PluginRef{
		Name: "logs", Version: "1.0.0", Git: "https://example.org/logs#main", Commit: strings.Repeat("a", 40), Digest: "old",
	}}
	click("git-plugin")
	m.Update(tea.PasteMsg{Content: old.Git})
	click("save")
	req := next("inspect_git_plugin")
	if req.Git != old.Git || req.Name != "" {
		t.Fatalf("inspection: %+v", req)
	}
	receive(req, old)
	if !strings.Contains(ansi.Strip(m.View().Content), old.Commit) {
		t.Fatal("missing commit")
	}
	click("install_git_plugin")
	req = next("install_git_plugin")
	if req.Git != old.Git || req.Digest != old.Digest || req.StationID != "" {
		t.Fatalf("install: %+v", req)
	}
	receive(req, nil)
	m.config.Plugins = []protocol.PluginRef{old.PluginRef}
	m.receive(result{req: protocol.Request{Op: "list"}, Reply: protocol.Reply{Settings: m.config, Sessions: m.sessions}}, time.Now())
	m.busy = true
	click("inspect-plugin")
	receive(next("inspect_plugin"), old)
	click("git-update")
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	req = next("inspect_git_plugin")
	if req.Git != old.Git || req.Name != old.Name || req.PreviousDigest != old.Digest {
		t.Fatalf("update inspection: %+v", req)
	}
	update := &protocol.Plugin{PluginRef: protocol.PluginRef{
		Name: "logs", Version: "1.1.0", Git: old.Git, Commit: strings.Repeat("b", 40), Digest: "new",
	}, Contributions: []protocol.Contribution{{Title: "Query", Permissions: []string{"logs.read"}}}}
	receive(req, update)
	m.config.Stations[0].Plugins = []string{"logs"}
	if !strings.Contains(ansi.Strip(m.View().Content), "Disable before updating: Default") {
		t.Fatal("missing active Station")
	}
	m.config.Stations[0].Plugins = nil
	if !strings.Contains(ansi.Strip(m.View().Content), "+ logs.read · new") {
		t.Fatal("missing new permission")
	}
	click("confirm-update")
	m.key(tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(m.pending) != 0 {
		t.Fatal("update confirmation must default to Cancel")
	}
	click("confirm-update")
	m.key(tea.KeyPressMsg{Code: tea.KeyDown})
	m.key(tea.KeyPressMsg{Code: tea.KeyEnter})
	req = next("update_git_plugin")
	if req.PreviousDigest != old.Digest || req.Digest != update.Digest || req.Git != update.Git || req.Name != update.Name {
		t.Fatalf("update: %+v", req)
	}
}
