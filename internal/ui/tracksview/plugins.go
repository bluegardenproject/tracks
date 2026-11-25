package tracksview

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/bluegardenproject/tracks/internal/plugins"
	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/ui/confirm"
	"github.com/bluegardenproject/tracks/internal/ui/source"
	"github.com/bluegardenproject/tracks/internal/ui/widget"
)

// pluginsTab is the Plugins tab's state.
type pluginsTab struct {
	entries []source.PluginEntry
	err     error
	// selected is an index into entries, -1 for the Add button.
	selected, offset, hover int
	// want is the plugin name to select once the list reloads.
	want string
	// editing is true while focus is in the right pane.
	editing      bool
	detailOffset int
	hoverAdd     bool
	hoverControl pluginControl
	form         pluginForm
	// pendingAdd and pendingUpdate hold an approval screen waiting for
	// the user's decision.
	pendingAdd    *source.PendingPluginAdd
	pendingUpdate *source.PendingPluginUpdate
	busy          bool // fetch, update, or decision in flight
	// confirm is the confirm popup for removing a plugin.
	confirm *pluginConfirm
	// leaving holds where to go once unsaved settings are handled.
	leaving *pluginLeave
	// mcp caches each engine's MCP servers for requires_mcp warnings.
	mcp    map[string]pluginMCPState
	notice notice
}

type pluginConfirm struct {
	name  string
	q     confirm.Question
	model confirm.Model
}

type pluginLeave struct {
	kind leaveKind
	row  int
	tab  int
}

type (
	pluginsMsg struct {
		entries []source.PluginEntry
		err     error
	}
	pluginAddPendingMsg struct {
		pending *source.PendingPluginAdd
		err     error
	}
	pluginAddedMsg struct {
		plugin store.Plugin
		err    error
	}
	pluginUpdatePendingMsg struct {
		name    string
		pending *source.PendingPluginUpdate
		change  plugins.Change
		err     error
	}
	pluginUpdatedMsg struct {
		name   string
		change plugins.Change
		err    error
	}
	pluginToggledMsg struct {
		name    string
		enabled bool
		err     error
	}
	pluginRemovedMsg struct {
		name string
		err  error
	}
	pluginSettingsSavedMsg struct {
		name string
		err  error
		then *pluginLeave
	}
)

func newPluginsTab() pluginsTab {
	return pluginsTab{
		selected: -1,
		hover:    -1,
		mcp:      map[string]pluginMCPState{},
	}
}

func (m Model) loadPlugins() tea.Cmd {
	if m.pluginSource == nil {
		return nil
	}
	src := m.pluginSource
	return func() tea.Msg {
		entries, err := src.List(context.Background())
		return pluginsMsg{entries, err}
	}
}

func (m Model) setPlugins(msg pluginsMsg) (Model, tea.Cmd) {
	p := &m.plugins
	p.entries, p.err = msg.entries, msg.err
	if p.want != "" {
		if i := slices.IndexFunc(p.entries, func(e source.PluginEntry) bool { return e.Name == p.want }); i >= 0 {
			p.selected = i
		}
		p.want = ""
	}
	p.selected = min(p.selected, len(p.entries)-1)
	if len(p.entries) == 0 {
		p.selected = -1
	} else if p.selected < 0 && !p.editing && p.pendingAdd == nil {
		p.selected = 0
	}
	if !p.editing && p.pendingAdd == nil && p.pendingUpdate == nil {
		m = m.showPlugin(p.selected)
	}
	m = m.scrollPlugins()
	if m.tab == tabPlugins {
		return m.checkPluginMCPs(false)
	}
	return m, nil
}

// showPlugin selects row i (-1 for Add) and resets the right pane form.
func (m Model) showPlugin(i int) Model {
	m.plugins.selected = i
	m.plugins.detailOffset = 0
	w := m.pluginInputWidth()
	if i >= 0 && i < len(m.plugins.entries) {
		m.plugins.form = newDetailPluginForm(m.plugins.entries[i], w)
	} else {
		m.plugins.form = newAddPluginForm(w)
	}
	return m.scrollPlugins()
}

func (m Model) scrollPlugins() Model {
	m.plugins.offset = keepVisible(m.plugins.selected, m.plugins.offset, m.pluginRows(), len(m.plugins.entries))
	return m
}

// pluginRequest moves to l, declining any open approval or asking about
// unsaved settings first.
func (m Model) pluginRequest(l pluginLeave) (Model, tea.Cmd) {
	if m.plugins.pendingAdd != nil || m.plugins.pendingUpdate != nil {
		declineCmd := m.abandonPending()
		next, cmd := m.pluginFollow(l)
		return next, tea.Batch(declineCmd, cmd)
	}
	if m.plugins.editing && m.plugins.selected >= 0 && m.plugins.form.dirty() {
		m.plugins.leaving = &l
		m.plugins.form.setFocus(pctlPromptSave)
		return m.scrollPluginDetail(), nil
	}
	return m.pluginFollow(l)
}

func (m Model) pluginFollow(l pluginLeave) (Model, tea.Cmd) {
	m.plugins.leaving, m.plugins.editing = nil, false
	m.plugins.form.blurAll()
	switch l.kind {
	case leaveRow:
		return m.showPlugin(l.row), nil
	case leaveNew:
		m = m.showPlugin(-1)
		m.plugins.editing = true
		return m, m.plugins.form.setFocus(pctlSource)
	case leaveTab:
		m = m.showPlugin(m.plugins.selected)
		return m.switchTab(l.tab)
	}
	return m.showPlugin(m.plugins.selected), nil
}

// abandonPending declines any active add/update session so its staging
// folder is cleaned up.
func (m *Model) abandonPending() tea.Cmd {
	var cmds []tea.Cmd
	if pa := m.plugins.pendingAdd; pa != nil {
		m.plugins.pendingAdd = nil
		cmds = append(cmds, func() tea.Msg {
			_, _ = pa.Decide(false)
			return nil
		})
	}
	if pu := m.plugins.pendingUpdate; pu != nil {
		m.plugins.pendingUpdate = nil
		cmds = append(cmds, func() tea.Msg {
			_, _ = pu.Decide(false)
			return nil
		})
	}
	m.plugins.busy = false
	return tea.Batch(cmds...)
}

func (m Model) pluginListKey(key string) (_ Model, _ tea.Cmd, ok bool) {
	p := m.plugins
	switch key {
	case "up", "k":
		return m.showPlugin(max(-1, p.selected-1)), nil, true
	case "down", "j":
		return m.showPlugin(min(len(p.entries)-1, p.selected+1)), nil, true
	case "enter":
		m.plugins.editing = true
		if p.selected < 0 {
			return m, m.plugins.form.setFocus(pctlSource), true
		}
		cmd := m.plugins.form.setFocus(pctlUpdate)
		return m.scrollPluginDetail(), cmd, true
	case "n", "a":
		next, cmd := m.pluginFollow(pluginLeave{kind: leaveNew})
		return next, cmd, true
	case "u":
		if p.selected >= 0 && p.selected < len(p.entries) && !p.busy {
			next, cmd := m.startPluginUpdate(p.entries[p.selected].Name)
			return next, cmd, true
		}
		return m, nil, true
	case "e":
		if p.selected >= 0 && p.selected < len(p.entries) && !p.busy {
			e := p.entries[p.selected]
			return m, m.togglePlugin(e.Name, !e.Enabled), true
		}
		return m, nil, true
	case "d", "delete", "backspace":
		if p.selected >= 0 && p.selected < len(p.entries) && !p.busy {
			return m.openRemoveConfirm(p.entries[p.selected]), nil, true
		}
		return m, nil, true
	case "r":
		if !p.busy {
			next, mcpCmd := m.checkPluginMCPs(true)
			return next, tea.Batch(next.loadPlugins(), mcpCmd), true
		}
		return m, nil, true
	}
	return m, nil, false
}

func (m Model) pluginDetailKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	p := &m.plugins
	key := msg.String()

	if p.leaving != nil {
		l := *p.leaving
		switch key {
		case "s":
			return m.savePluginSettings(&l)
		case "d":
			return m.pluginFollow(l)
		case "c", "esc":
			p.leaving = nil
			cmd := p.form.setFocus(pctlSaveSettings)
			return m.scrollPluginDetail(), cmd
		case "left", "shift+tab", "h":
			m.movePluginPromptFocus(-1)
			return m.scrollPluginDetail(), nil
		case "right", "tab", "l":
			m.movePluginPromptFocus(1)
			return m.scrollPluginDetail(), nil
		case "enter", "space":
			return m.pressPluginControl(p.form.focus)
		}
		return m, nil
	}

	if p.pendingAdd != nil || p.pendingUpdate != nil {
		switch key {
		case "esc":
			return m.decidePending(false)
		case "left", "right", "tab", "shift+tab", "h", "l":
			if p.form.focus == pctlApprove {
				p.form.focus = pctlDecline
			} else {
				p.form.focus = pctlApprove
			}
			return m, nil
		case "up", "k":
			return m.scrollPluginDetailBy(-1), nil
		case "down", "j":
			return m.scrollPluginDetailBy(1), nil
		case "enter", "space":
			return m.decidePending(p.form.focus == pctlApprove)
		}
		return m, nil
	}

	if p.busy {
		return m, nil
	}

	f := &p.form
	switch key {
	case "esc":
		return m.pluginRequest(pluginLeave{kind: leaveForm})
	case "tab", "down":
		cmd := m.movePluginFocus(1)
		return m.scrollPluginDetail(), cmd
	case "shift+tab", "up":
		cmd := m.movePluginFocus(-1)
		return m.scrollPluginDetail(), cmd
	case "left", "right":
		if i, ok := f.focus.settingIndex(); ok && i < len(f.settings) && f.settings[i].isEnum() {
			delta := 1
			if key == "left" {
				delta = -1
			}
			f.settings[i].cycle(delta)
			return m, nil
		}
		if f.input(f.focus) == nil {
			delta := 1
			if key == "left" {
				delta = -1
			}
			cmd := m.movePluginFocus(delta)
			return m.scrollPluginDetail(), cmd
		}
	case "enter":
		next, cmd := m.pressPluginControl(f.focus)
		return next.scrollPluginDetail(), cmd
	case "space":
		if f.input(f.focus) == nil {
			next, cmd := m.pressPluginControl(f.focus)
			return next.scrollPluginDetail(), cmd
		}
	}

	in := f.input(f.focus)
	if in == nil {
		return m, nil
	}
	before := in.Value()
	var cmd tea.Cmd
	*in, cmd = widget.UpdateInput(*in, msg)
	if in.Value() != before {
		if f.focus == pctlSource {
			f.addErr = ""
		} else if i, ok := f.focus.settingIndex(); ok && i < len(f.settings) {
			f.settings[i].err = ""
		}
	}
	return m, cmd
}

func (m *Model) movePluginPromptFocus(delta int) {
	buttons := []pluginControl{pctlPromptSave, pctlPromptDiscard, pctlPromptCancel}
	at := slices.Index(buttons, m.plugins.form.focus)
	if at < 0 {
		at = 0
	}
	m.plugins.form.focus = buttons[(at+delta%len(buttons)+len(buttons))%len(buttons)]
}

func (m Model) pluginPaste(msg tea.Msg) (Model, tea.Cmd) {
	p := &m.plugins
	in := p.form.input(p.form.focus)
	if !p.editing || in == nil || p.leaving != nil || p.pendingAdd != nil || p.pendingUpdate != nil || p.busy {
		return m, nil
	}
	var cmd tea.Cmd
	*in, cmd = in.Update(msg)
	if p.form.focus == pctlSource {
		p.form.addErr = ""
	} else if i, ok := p.form.focus.settingIndex(); ok && i < len(p.form.settings) {
		p.form.settings[i].err = ""
	}
	return m, cmd
}

func (m *Model) movePluginFocus(delta int) tea.Cmd {
	order := m.pluginFocusOrder()
	if len(order) == 0 {
		return nil
	}
	at := slices.Index(order, m.plugins.form.focus)
	if at < 0 {
		return m.plugins.form.setFocus(order[0])
	}
	next := order[(at+delta%len(order)+len(order))%len(order)]
	return m.plugins.form.setFocus(next)
}

func (m Model) pluginFocusOrder() []pluginControl {
	p := m.plugins
	if p.pendingAdd != nil || p.pendingUpdate != nil {
		return []pluginControl{pctlApprove, pctlDecline}
	}
	if p.selected < 0 {
		return []pluginControl{pctlSource, pctlAdd}
	}
	order := []pluginControl{pctlUpdate, pctlToggle, pctlRemove}
	for i := range p.form.settings {
		order = append(order, pctlSetting+pluginControl(i))
	}
	if p.form.dirty() {
		order = append(order, pctlSaveSettings)
	}
	return order
}
