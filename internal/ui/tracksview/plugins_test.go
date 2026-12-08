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
				MCP: []string{"servers/jira"}, RequiresMCP: []plugin.MCPRequirement{{Server: "datadog"}},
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

func TestPluginMissingConnectorsByName(t *testing.T) {
	const eu = "Mixpanel EU MCP (For Agent Intent & Platform)"
	entry := source.PluginEntry{
		Engines: []string{"claude"},
		Approval: plugin.ApprovalOf(plugin.Manifest{
			Name: "growth",
			Components: []plugin.Component{
				{Kind: plugin.Train, Name: "analyst", Lifecycle: "one-shot", Permissions: "read", Brief: "briefs/a.md",
					RequiresMCP: []plugin.MCPRequirement{{Server: "Mixpanel"}, {Server: eu}}},
			},
		}),
	}
	m := Model{plugins: pluginsTab{mcp: map[string]pluginMCPState{"claude": {checked: true, servers: []agents.MCPServer{
		{Name: "claude.ai Mixpanel", State: agents.MCPReady},
	}}}}}
	missing, checked, _, _ := m.missingMCPs(entry)
	if !checked || len(missing) != 1 || missing[0].server != eu || !slices.Equal(missing[0].engines, []string{"claude"}) {
		t.Fatalf("with only the US connector, missing = %+v", missing)
	}

	m.plugins.mcp["claude"] = pluginMCPState{checked: true, servers: []agents.MCPServer{
		{Name: "claude.ai Mixpanel", State: agents.MCPReady},
		{Name: "claude.ai Mixpanel EU MCP (For Agent Intent &  Platform)", State: agents.MCPReady},
	}}
	if missing, _, _, _ := m.missingMCPs(entry); len(missing) != 0 {
		t.Errorf("with both connectors, missing = %+v", missing)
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
	// Tab to Save settings and press Enter -> inline validation error, focus moves to limit.
	m = settle(m, tabKey, enterKey)
	if len(fp.saved) != 0 {
		t.Fatalf("should not save invalid int: %+v", fp.saved)
	}
	if m.plugins.form.focus != pctlSetting+3 {
		t.Fatalf("focus after invalid save = %d, want pctlSetting+3 (%d)", m.plugins.form.focus, pctlSetting+3)
	}
	if !strings.Contains(plainView(m), "should be a whole number") {
		t.Errorf("expected int validation error:\n%s", plainView(m))
	}

	// Fix limit to 15 and save.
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

func TestPluginMCPRefreshOnReopenAndKey(t *testing.T) {
	fp := &fakePlugins{entries: []source.PluginEntry{samplePluginEntry()}}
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
	if !strings.Contains(view, "Missing MCP server datadog") {
		t.Fatalf("expected initial missing MCP warning:\n%s", view)
	}
	if !strings.Contains(view, "r refresh") {
		t.Errorf("expected refresh key in help line:\n%s", view)
	}

	// User logs in to datadog externally, then switches away and back to Plugins.
	fe.mcp = append(fe.mcp, agents.MCPServer{Name: "datadog", Status: "connected", State: agents.MCPReady})
	m = settle(m, tabKey)
	if m.tab != tabSettings {
		t.Fatalf("tab = %d, want tabSettings", m.tab)
	}
	next, cmd := m.Update(shiftTabKey)
	m = next.(Model)
	if m.tab != tabPlugins {
		t.Fatalf("tab = %d, want tabPlugins", m.tab)
	}
	// While the refresh is in flight, the cached warning stays visible.
	if !m.plugins.mcp["claude"].checking {
		t.Fatal("expected claude MCP refresh to be in flight on tab reopen")
	}
	if inFlight := plainView(m); !strings.Contains(inFlight, "Missing MCP server datadog") || strings.Contains(inFlight, "Checking required MCP servers") {
		t.Errorf("expected cached warning while refresh runs:\n%s", inFlight)
	}
	if cmd != nil {
		if out := cmd(); out != nil {
			m = settle(m, out)
		}
	}
	if after := plainView(m); strings.Contains(after, "Missing MCP server datadog") || !strings.Contains(after, "Required MCP servers available: datadog") {
		t.Errorf("expected refreshed MCP available status:\n%s", after)
	}

	// Press 'r' to refresh again after datadog disappears; cached available status stays while running.
	fe.mcp = []agents.MCPServer{{Name: "linear", Status: "connected", State: agents.MCPReady}}
	next, cmd = m.Update(tea.KeyPressMsg{Code: 'r', Text: "r"})
	m = next.(Model)
	if !m.plugins.mcp["claude"].checking {
		t.Fatal("expected claude MCP refresh to be in flight on 'r'")
	}
	if inFlight := plainView(m); !strings.Contains(inFlight, "Required MCP servers available: datadog") {
		t.Errorf("expected cached available status while 'r' refresh runs:\n%s", inFlight)
	}
	if cmd != nil {
		if out := cmd(); out != nil {
			m = settle(m, out)
		}
	}
	if after := plainView(m); !strings.Contains(after, "Missing MCP server datadog") {
		t.Errorf("expected missing MCP warning after 'r' refresh:\n%s", after)
	}
}

func TestPluginUpdateCheckDroppedWhenTabInactive(t *testing.T) {
	entry := samplePluginEntry()
	fp := &fakePlugins{entries: []source.PluginEntry{entry}}
	declined := false
	fp.updateFn = func(name string) (*source.PendingPluginUpdate, plugins.Change, error) {
		ch := plugins.Change{
			Name:     name,
			From:     "1234567",
			To:       "abcdef0",
			Approval: entry.Approval,
			Ask:      true,
		}
		return &source.PendingPluginUpdate{
			Change: ch,
			Decide: func(ok bool) (plugins.Change, error) {
				if !ok {
					declined = true
					return ch, plugins.ErrDeclined
				}
				return ch, nil
			},
		}, ch, nil
	}

	m := openPluginsTab(t, fp, nil)
	// Start update from list, keeping the in-flight cmd pending.
	next, updateCmd := m.Update(tea.KeyPressMsg{Code: 'u', Text: "u"})
	m = next.(Model)
	if !m.plugins.busy || updateCmd == nil {
		t.Fatalf("expected busy update check, busy=%v cmd=%v", m.plugins.busy, updateCmd != nil)
	}

	// Switch to another tab before the update check finishes.
	m = settle(m, tabKey)
	if m.tab == tabPlugins {
		t.Fatal("expected to leave Plugins tab")
	}

	// Deliver the update check result while Plugins is inactive.
	m = settle(m, updateCmd())
	if m.plugins.pendingUpdate != nil {
		t.Fatal("expected pendingUpdate to be dropped when Plugins tab is inactive")
	}
	if m.plugins.editing || m.plugins.busy {
		t.Fatalf("expected editing=false busy=false, got editing=%v busy=%v", m.plugins.editing, m.plugins.busy)
	}
	if !declined {
		t.Fatal("expected dropped pending update to be declined for cleanup")
	}
	if !strings.Contains(m.plugins.notice.text, "update check finished: open Update again") {
		t.Errorf("unexpected notice: %q", m.plugins.notice.text)
	}
}

func TestPluginPromptSaveValidationMovesFocus(t *testing.T) {
	entry := samplePluginEntry()
	fp := &fakePlugins{entries: []source.PluginEntry{entry}}
	m := openPluginsTab(t, fp, nil)

	// Enter details pane and move to limit (setting 3), enter invalid int.
	m = settle(m, enterKey, tabKey, tabKey, tabKey, tabKey, tabKey, tabKey)
	if m.plugins.form.focus != pctlSetting+3 {
		t.Fatalf("focus = %d, want pctlSetting+3 (%d)", m.plugins.form.focus, pctlSetting+3)
	}
	m = typeText(m, "abc")

	// Esc opens unsaved-settings prompt focused on Save.
	m = settle(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.plugins.leaving == nil || m.plugins.form.focus != pctlPromptSave {
		t.Fatalf("leaving=%v focus=%d, want prompt focused on Save", m.plugins.leaving, m.plugins.form.focus)
	}

	// Confirm Save from the prompt -> validation fails, focus moves to limit with its error shown.
	m = settle(m, enterKey)
	if m.plugins.leaving != nil {
		t.Fatal("expected unsaved-settings prompt to close on validation failure")
	}
	if m.plugins.form.focus != pctlSetting+3 {
		t.Fatalf("focus = %d, want pctlSetting+3 (%d)", m.plugins.form.focus, pctlSetting+3)
	}
	if !m.plugins.form.settings[3].input.Focused() {
		t.Fatal("expected invalid setting input to be focused")
	}
	if !strings.Contains(plainView(m), "should be a whole number") {
		t.Errorf("expected validation error in view:\n%s", plainView(m))
	}

	// Server-side SettingError from prompt Save also moves focus to the offending field.
	m.plugins.form.settings[3].input.SetValue("15")
	fp.saveErr = plugin.SettingError{Name: "adr_dir", Message: "bad path"}
	m = settle(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.plugins.leaving == nil || m.plugins.form.focus != pctlPromptSave {
		t.Fatalf("leaving=%v focus=%d, want prompt focused on Save", m.plugins.leaving, m.plugins.form.focus)
	}
	m = settle(m, enterKey)
	if m.plugins.leaving != nil || m.plugins.form.focus != pctlSetting {
		t.Fatalf("after server SettingError: leaving=%v focus=%d, want nil and pctlSetting (%d)", m.plugins.leaving, m.plugins.form.focus, pctlSetting)
	}
	if !strings.Contains(plainView(m), "bad path") {
		t.Errorf("expected server setting error in view:\n%s", plainView(m))
	}
}

func TestPluginDeclineIsSynchronous(t *testing.T) {
	entry := samplePluginEntry()
	addDeclines, updateDeclines := 0, 0
	fp := &fakePlugins{entries: []source.PluginEntry{entry}}
	fp.addFn = func(string) (*source.PendingPluginAdd, error) {
		return &source.PendingPluginAdd{
			Proposal: plugins.Proposal{
				Manifest: plugin.Manifest{Name: "other"},
				Approval: entry.Approval,
				Source:   plugins.Source{URL: "https://github.com/org/other.git"},
				Commit:   "1234567890abcdef",
			},
			Decide: func(approve bool) (store.Plugin, error) {
				if !approve {
					addDeclines++
					return store.Plugin{}, plugins.ErrDeclined
				}
				return entry.Plugin, nil
			},
		}, nil
	}
	fp.updateFn = func(name string) (*source.PendingPluginUpdate, plugins.Change, error) {
		ch := plugins.Change{Name: name, From: "1234567", To: "abcdef0", Approval: entry.Approval, Ask: true}
		return &source.PendingPluginUpdate{
			Change: ch,
			Decide: func(ok bool) (plugins.Change, error) {
				if !ok {
					updateDeclines++
					return ch, plugins.ErrDeclined
				}
				return ch, nil
			},
		}, ch, nil
	}

	m := openPluginsTab(t, fp, nil)

	// Open Add approval, then decline without running the returned cleanup cmd yet.
	m = settle(m, tea.KeyPressMsg{Code: 'n', Text: "n"})
	m = typeText(m, "https://github.com/org/other.git")
	m = settle(m, enterKey)
	if m.plugins.pendingAdd == nil {
		t.Fatal("expected pendingAdd")
	}
	next, cleanupCmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = next.(Model)
	if m.plugins.pendingAdd != nil || m.plugins.editing || m.plugins.notice.text != "Not installed." {
		t.Fatalf("after sync add decline: pendingAdd=%v editing=%v notice=%q", m.plugins.pendingAdd, m.plugins.editing, m.plugins.notice.text)
	}
	// User immediately starts a new Add before cleanup finishes; cleanup must not emit a racing msg.
	m = settle(m, tea.KeyPressMsg{Code: 'n', Text: "n"})
	if !m.plugins.editing || m.plugins.form.focus != pctlSource {
		t.Fatalf("expected Add form focused, editing=%v focus=%d", m.plugins.editing, m.plugins.form.focus)
	}
	if cleanupCmd == nil {
		t.Fatal("expected cleanup cmd for declined add")
	}
	if late := cleanupCmd(); late != nil {
		t.Fatalf("expected nil msg from add decline cleanup, got %T", late)
	}
	if addDeclines != 1 {
		t.Fatalf("addDeclines = %d, want 1", addDeclines)
	}

	// Same for Update approval decline.
	m = settle(m, tea.KeyPressMsg{Code: tea.KeyEscape}, tea.KeyPressMsg{Code: 'j', Text: "j"}, tea.KeyPressMsg{Code: 'u', Text: "u"})
	if m.plugins.pendingUpdate == nil {
		t.Fatal("expected pendingUpdate")
	}
	next, cleanupCmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = next.(Model)
	if m.plugins.pendingUpdate != nil || m.plugins.editing || m.plugins.notice.text != "Update declined." {
		t.Fatalf("after sync update decline: pendingUpdate=%v editing=%v notice=%q", m.plugins.pendingUpdate, m.plugins.editing, m.plugins.notice.text)
	}
	if cleanupCmd == nil {
		t.Fatal("expected cleanup cmd for declined update")
	}
	if late := cleanupCmd(); late != nil {
		t.Fatalf("expected nil msg from update decline cleanup, got %T", late)
	}
	if updateDeclines != 1 {
		t.Fatalf("updateDeclines = %d, want 1", updateDeclines)
	}
}

func TestPluginSettingDescriptionsShownUnderFields(t *testing.T) {
	entry := samplePluginEntry()
	long := "Your Datadog env tags, comma-separated, the default first (for example production, staging). Empty means every environment we can find, across all of the accounts you have connected."
	entry.SettingsSchema[0].Description = long
	entry.SettingsSchema[1].Description = "How deep the planner digs."
	entry.SettingsSchema[2].Description = "Stop at the first failing check."
	fp := &fakePlugins{entries: []source.PluginEntry{entry}}
	m := openPluginsTab(t, fp, nil)

	lines := strings.Split(plainView(m), "\n")
	find := func(sub string) int {
		for i, l := range lines {
			if strings.Contains(l, sub) {
				return i
			}
		}
		t.Fatalf("view doesn't show %q:\n%s", sub, strings.Join(lines, "\n"))
		return -1
	}
	if find("Your Datadog env tags") <= find("adr_dir") {
		t.Errorf("the description should sit under its setting")
	}
	if find("How deep the planner digs.") <= find("mode") || find("Stop at the first failing check.") <= find("strict") {
		t.Errorf("descriptions should sit under their settings")
	}
	for _, l := range lines {
		if strings.Contains(l, "Your Datadog env tags") && strings.Contains(l, "you have connected") {
			t.Errorf("a long description should wrap, got one line: %q", l)
		}
	}
	find("you have connected.")

	plain := samplePluginEntry()
	m = openPluginsTab(t, &fakePlugins{entries: []source.PluginEntry{plain}}, nil)
	view := plainView(m)
	for _, absent := range []string{"Your Datadog", "How deep", "Stop at the first"} {
		if strings.Contains(view, absent) {
			t.Errorf("a setting without a description shows %q", absent)
		}
	}
}
