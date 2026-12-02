package tracksview

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/plugin"
	"github.com/bluegardenproject/tracks/internal/plugins"
	"github.com/bluegardenproject/tracks/internal/settings"
	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/theme"
	"github.com/bluegardenproject/tracks/internal/ui/source"
)

type fakePlugins struct {
	entries   []source.PluginEntry
	listErr   error
	addFn     func(raw string) (*source.PendingPluginAdd, error)
	updateFn  func(name string) (*source.PendingPluginUpdate, plugins.Change, error)
	toggleErr error
	removeErr error
	saveErr   error
	saved     map[string]map[string]any
	removed   []string
	toggled   map[string]bool
}

func (f *fakePlugins) List(context.Context) ([]source.PluginEntry, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return slices.Clone(f.entries), nil
}

func (f *fakePlugins) StartAdd(_ context.Context, raw string) (*source.PendingPluginAdd, error) {
	if f.addFn != nil {
		return f.addFn(raw)
	}
	return nil, errors.New("unexpected add")
}

func (f *fakePlugins) StartUpdate(_ context.Context, name string) (*source.PendingPluginUpdate, plugins.Change, error) {
	if f.updateFn != nil {
		return f.updateFn(name)
	}
	return nil, plugins.Change{Name: name, Current: true}, nil
}

func (f *fakePlugins) SetEnabled(_ context.Context, name string, enabled bool) error {
	if f.toggleErr != nil {
		return f.toggleErr
	}
	if f.toggled == nil {
		f.toggled = map[string]bool{}
	}
	f.toggled[name] = enabled
	for i := range f.entries {
		if f.entries[i].Name == name {
			f.entries[i].Enabled = enabled
		}
	}
	return nil
}

func (f *fakePlugins) Remove(_ context.Context, name string) error {
	if f.removeErr != nil {
		return f.removeErr
	}
	f.removed = append(f.removed, name)
	f.entries = slices.DeleteFunc(f.entries, func(e source.PluginEntry) bool { return e.Name == name })
	return nil
}

func (f *fakePlugins) SaveSettings(_ context.Context, name string, values map[string]any) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	if f.saved == nil {
		f.saved = map[string]map[string]any{}
	}
	f.saved[name] = values
	for i := range f.entries {
		if f.entries[i].Name == name {
			f.entries[i].Settings = values
		}
	}
	return nil
}

func openPluginsTab(t *testing.T, fp *fakePlugins, fe *fakeEngines) Model {
	t.Helper()
	cfg := Config{Version: "test", Theme: theme.Default(), Plugins: fp}
	if fe != nil {
		cfg.Engines = fe
	}
	m := New(cfg)
	// Plugins sits right before Settings: Shift+Tab -> Settings, Shift+Tab -> Plugins.
	return settle(m, tea.WindowSizeMsg{Width: 140, Height: 45}, shiftTabKey, shiftTabKey)
}

func samplePluginEntry() source.PluginEntry {
	m := plugin.Manifest{
		Name: "acme-planning",
		Settings: []plugin.Setting{
			{Name: "adr_dir", Type: "string", Default: "docs/adr"},
			{Name: "mode", Type: "string", Values: []string{"fast", "deep"}, Default: "fast"},
			{Name: "strict", Type: "bool", Default: true},
			{Name: "limit", Type: "int", Default: 5},
		},
		Components: []plugin.Component{
			{Kind: plugin.Track, Name: "custom-planner", Base: "plan", Brief: "briefs/planner.md", Context: []string{"ctx/adrs"}},
			{Kind: plugin.Train, Name: "research", Lifecycle: "one-shot", Permissions: "read",
				Hosts: []string{"*.atlassian.net"}, Brief: "briefs/research.md",
				MCP: []string{"servers/jira"}, RequiresMCP: []string{"datadog"},
				Relay: &plugin.Relay{Sends: []string{"report"}, Reads: true}},
		},
	}
	return source.PluginEntry{
		Plugin: store.Plugin{
			Name:    "acme-planning",
			Source:  "https://github.com/org/acme.git",
			Ref:     "v1",
			Pinned:  "1234567890abcdef",
			Dir:     "/tmp/plugins/acme-planning/1234567890abcdef",
			Enabled: true,
		},
		Approval:       plugin.ApprovalOf(m),
		SettingsSchema: m.Settings,
		Settings:       plugin.ResolveSettings(m.Settings, nil),
	}
}

func TestPluginsTabPlacedBeforeSettings(t *testing.T) {
	if tabPlugins != tabSettings-1 {
		t.Fatalf("tabPlugins = %d, tabSettings = %d; want Plugins right before Settings", tabPlugins, tabSettings)
	}
	m := openPluginsTab(t, &fakePlugins{}, nil)
	if m.tab != tabPlugins {
		t.Fatalf("tab = %d, want tabPlugins (%d)", m.tab, tabPlugins)
	}
	if view := plainView(m); !strings.Contains(view, "Plugins") || !strings.Contains(view, "No plugins yet") {
		t.Errorf("empty plugins view unexpected:\n%s", view)
	}
}

func TestPluginsListAndMissingMCPWarning(t *testing.T) {
	local := source.PluginEntry{
		Plugin: store.Plugin{
			Name:    "dev-helper",
			Source:  "/src/dev-helper",
			Local:   true,
			Dir:     "/tmp/plugins/dev-helper/local",
			Enabled: false,
		},
		Approval: plugin.ApprovalOf(plugin.Manifest{
			Name: "dev-helper",
			Components: []plugin.Component{
				{Kind: plugin.Train, Name: "scout", Lifecycle: "one-shot", Permissions: "read", Brief: "briefs/scout.md"},
			},
		}),
	}
	fp := &fakePlugins{entries: []source.PluginEntry{samplePluginEntry(), local}}
	fe := &fakeEngines{
		saved: settings.Engines{Claude: &settings.Engine{}, Cursor: &settings.Engine{}},
		found: map[string]agents.Found{
			"claude": {Path: "/bin/claude", Version: "2.0"},
			"cursor": {Path: "/bin/cursor-agent", Version: "1.0"},
		},
		mcp: []agents.MCPServer{{Name: "linear", Status: "connected", State: agents.MCPReady}},
	}
	m := openPluginsTab(t, fp, fe)
	view := plainView(m)
	for _, want := range []string{
		"acme-planning", "1234567", "enabled", "track custom-planner, train research",
		"dev-helper", "local", "disabled", "train scout · /src/dev-helper",
		"⚠", "Missing MCP server datadog for claude, cursor",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("plugins view lacks %q:\n%s", want, view)
		}
	}
}

func TestPluginAddApproveAndDecline(t *testing.T) {
	entry := samplePluginEntry()
	proposal := plugins.Proposal{
		Manifest: plugin.Manifest{Name: entry.Name},
		Approval: entry.Approval,
		Warnings: []string{"protocol 1.1 is newer"},
		Source:   plugins.Source{URL: "https://github.com/org/acme.git", Ref: "v1"},
		Commit:   "1234567890abcdef",
	}
	fp := &fakePlugins{}
	declinedCount := 0
	fp.addFn = func(raw string) (*source.PendingPluginAdd, error) {
		if raw != "https://github.com/org/acme.git@v1" {
			return nil, errors.New("unexpected source: " + raw)
		}
		return &source.PendingPluginAdd{
			Proposal: proposal,
			Decide: func(approve bool) (store.Plugin, error) {
				if !approve {
					declinedCount++
					return store.Plugin{}, plugins.ErrDeclined
				}
				fp.entries = append(fp.entries, entry)
				return entry.Plugin, nil
			},
		}, nil
	}

	m := openPluginsTab(t, fp, nil)
	// Press 'n' to focus Add source input, type URL, press Enter.
	m = settle(m, tea.KeyPressMsg{Code: 'n', Text: "n"})
	m = typeText(m, "https://github.com/org/acme.git@v1")
	m = settle(m, enterKey)

	view := plainView(m)
	for _, want := range []string{
		"Approve acme-planning",
		"Warning: protocol 1.1 is newer",
		"track custom-planner",
		"train research",
		"*.atlassian.net",
		"servers/jira",
		"datadog",
		"Runs code, as you, once approved:",
		"Approve",
		"Decline",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("approval screen lacks %q:\n%s", want, view)
		}
	}

	// Decline with Esc.
	m = settle(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if declinedCount != 1 || len(fp.entries) != 0 {
		t.Fatalf("after decline: declined=%d entries=%d", declinedCount, len(fp.entries))
	}

	// Add again and Approve.
	m = settle(m, tea.KeyPressMsg{Code: 'n', Text: "n"})
	m = typeText(m, "https://github.com/org/acme.git@v1")
	m = settle(m, enterKey)
	m = settle(m, enterKey) // Approve is focused by default.
	if len(fp.entries) != 1 || m.plugins.entries[0].Name != "acme-planning" {
		t.Fatalf("after approve: entries=%+v", m.plugins.entries)
	}
	if !strings.Contains(plainView(m), "Installed acme-planning.") {
		t.Errorf("missing install notice:\n%s", plainView(m))
	}
}

func TestPluginUpdateDiffAndApproval(t *testing.T) {
	entry := samplePluginEntry()
	fp := &fakePlugins{entries: []source.PluginEntry{entry}}
	approved := false
	fp.updateFn = func(name string) (*source.PendingPluginUpdate, plugins.Change, error) {
		ch := plugins.Change{
			Name:         name,
			From:         "1234567",
			To:           "abcdef0",
			ManifestDiff: "- permissions: read\n+ permissions: commands\n",
			Code:         []string{"servers/jira/server.sh"},
			Widens:       []string{"research: permissions commands, were read"},
			Approval:     entry.Approval,
			Ask:          true,
		}
		return &source.PendingPluginUpdate{
			Change: ch,
			Decide: func(ok bool) (plugins.Change, error) {
				if !ok {
					return ch, plugins.ErrDeclined
				}
				approved = true
				return ch, nil
			},
		}, ch, nil
	}

	m := openPluginsTab(t, fp, nil)
	m = settle(m, tea.KeyPressMsg{Code: 'u', Text: "u"})
	view := plainView(m)
	for _, want := range []string{
		"Update acme-planning",
		"1234567 → abcdef0",
		"servers/jira/server.sh",
		"It now asks for more",
		"research: permissions commands, were read",
		"Approve update",
		"Decline",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("update approval screen lacks %q:\n%s", want, view)
		}
	}

	m = settle(m, enterKey)
	if !approved {
		t.Fatal("expected update approval to run")
	}
	if !strings.Contains(plainView(m), "Updated acme-planning.") {
		t.Errorf("missing update notice:\n%s", plainView(m))
	}
}

func TestPluginEnableDisableAndRemoveConfirm(t *testing.T) {
	entry := samplePluginEntry()
	fp := &fakePlugins{entries: []source.PluginEntry{entry}}
	m := openPluginsTab(t, fp, nil)

	// Disable with 'e'.
	m = settle(m, tea.KeyPressMsg{Code: 'e', Text: "e"})
	if fp.entries[0].Enabled {
		t.Fatal("expected plugin to be disabled")
	}
	if !strings.Contains(plainView(m), "Disabled acme-planning.") {
		t.Errorf("missing disabled notice:\n%s", plainView(m))
	}

	// Open remove confirm popup with 'd'.
	m = settle(m, tea.KeyPressMsg{Code: 'd', Text: "d"})
	if m.plugins.confirm == nil {
		t.Fatal("expected confirm popup to open")
	}
	view := plainView(m)
	for _, want := range []string{"Remove acme-planning?", "Its folder and settings are deleted.", "Remove plugin", "Cancel"} {
		if !strings.Contains(view, want) {
			t.Errorf("confirm popup lacks %q:\n%s", want, view)
		}
	}

	// Cancel with Esc keeps the plugin.
	m = settle(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.plugins.confirm != nil || len(fp.entries) != 1 {
		t.Fatalf("after cancel: confirm=%v entries=%d", m.plugins.confirm, len(fp.entries))
	}

	// Confirm with 'd' then 'y' removes it.
	m = settle(m, tea.KeyPressMsg{Code: 'd', Text: "d"}, tea.KeyPressMsg{Code: 'y', Text: "y"})
	if len(fp.removed) != 1 || fp.removed[0] != "acme-planning" || len(fp.entries) != 0 {
		t.Fatalf("after confirm: removed=%v entries=%d", fp.removed, len(fp.entries))
	}
}

func TestPluginSettingsEditValidateAndSave(t *testing.T) {
	entry := samplePluginEntry()
	fp := &fakePlugins{entries: []source.PluginEntry{entry}}
	m := openPluginsTab(t, fp, nil)

	// Enter details pane (focuses Update), Tab past Update/Disable/Remove to adr_dir (setting 0).
	m = settle(m, enterKey, tabKey, tabKey, tabKey)
	if m.plugins.form.focus != pctlSetting {
		t.Fatalf("focus = %d, want pctlSetting (%d)", m.plugins.form.focus, pctlSetting)
	}
	m = typeText(m, "/custom")

	// Tab to mode (enum) and cycle from fast -> deep with Right.
	m = settle(m, tabKey, tea.KeyPressMsg{Code: tea.KeyRight})
	// Tab to strict (bool) and toggle from true -> false with Space.
	m = settle(m, tabKey, tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	// Tab to limit (int), type invalid text, try to save.
	m = settle(m, tabKey)
	m = typeText(m, "abc")
	// Tab to Save settings and press Enter -> inline validation error.
	m = settle(m, tabKey, enterKey)
	if len(fp.saved) != 0 {
		t.Fatalf("should not save invalid int: %+v", fp.saved)
	}
	if !strings.Contains(plainView(m), "should be a whole number") {
		t.Errorf("expected int validation error:\n%s", plainView(m))
	}

	// Fix limit to 15 and save.
	m = settle(m, shiftTabKey)
	m.plugins.form.settings[3].input.SetValue("15")
	m = settle(m, tabKey, enterKey)
	saved := fp.saved["acme-planning"]
	if saved == nil || saved["adr_dir"] != "docs/adr/custom" || saved["mode"] != "deep" || saved["strict"] != false || saved["limit"] != 15 {
		t.Fatalf("saved settings = %+v", saved)
	}
	if !strings.Contains(plainView(m), "Saved acme-planning settings.") {
		t.Errorf("missing saved notice:\n%s", plainView(m))
	}
}

func TestPluginReviewRegressions(t *testing.T) {
	entry := samplePluginEntry()
	fp := &fakePlugins{entries: []source.PluginEntry{entry}}

	// Without configured engines, don't claim required MCP servers are available.
	m := openPluginsTab(t, fp, nil)
	if strings.Contains(plainView(m), "Required MCP servers available") {
		t.Errorf("should not claim MCP available when no engine was checked:\n%s", plainView(m))
	}

	// Unsaved settings prompt: Tab cycles buttons, Esc restores focus to Save settings.
	m = settle(m, enterKey, tabKey, tabKey, tabKey)
	m = typeText(m, "/edit")
	m = settle(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.plugins.leaving == nil || m.plugins.form.focus != pctlPromptSave {
		t.Fatalf("leaving=%v focus=%d, want leaving set and pctlPromptSave", m.plugins.leaving, m.plugins.form.focus)
	}
	m = settle(m, tabKey)
	if m.plugins.form.focus != pctlPromptDiscard {
		t.Fatalf("after Tab in prompt: focus=%d, want pctlPromptDiscard", m.plugins.form.focus)
	}
	m = settle(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.plugins.leaving != nil || m.plugins.form.focus != pctlSaveSettings {
		t.Fatalf("after Esc in prompt: leaving=%v focus=%d, want nil and pctlSaveSettings", m.plugins.leaving, m.plugins.form.focus)
	}
}
