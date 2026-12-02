package tracksview

import (
	"context"
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/bluegardenproject/tracks/internal/plugin"
	"github.com/bluegardenproject/tracks/internal/ui/confirm"
	"github.com/bluegardenproject/tracks/internal/ui/source"
)

func (m Model) pressPluginControl(c pluginControl) (Model, tea.Cmd) {
	p := &m.plugins
	if i, ok := c.settingIndex(); ok && i < len(p.form.settings) {
		sf := &p.form.settings[i]
		switch {
		case sf.schema.Type == "bool":
			sf.boolVal = !sf.boolVal
			sf.err = ""
		case sf.isEnum():
			sf.cycle(1)
		default:
			return m, m.movePluginFocus(1)
		}
		return m, nil
	}
	switch c {
	case pctlSource, pctlAdd:
		return m.startPluginAdd()
	case pctlApprove:
		return m.decidePending(true)
	case pctlDecline:
		return m.decidePending(false)
	case pctlUpdate:
		if p.selected >= 0 && p.selected < len(p.entries) {
			return m.startPluginUpdate(p.entries[p.selected].Name)
		}
	case pctlToggle:
		if p.selected >= 0 && p.selected < len(p.entries) {
			e := p.entries[p.selected]
			return m, m.togglePlugin(e.Name, !e.Enabled)
		}
	case pctlRemove:
		if p.selected >= 0 && p.selected < len(p.entries) {
			return m.openRemoveConfirm(p.entries[p.selected]), nil
		}
	case pctlSaveSettings, pctlPromptSave:
		if p.leaving != nil {
			l := *p.leaving
			return m.savePluginSettings(&l)
		}
		return m.savePluginSettings(nil)
	case pctlPromptDiscard:
		if p.leaving != nil {
			return m.pluginFollow(*p.leaving)
		}
	case pctlPromptCancel:
		p.leaving = nil
		cmd := p.form.setFocus(pctlSaveSettings)
		return m.scrollPluginDetail(), cmd
	}
	return m, nil
}

func (m Model) startPluginAdd() (Model, tea.Cmd) {
	if m.pluginSource == nil {
		return m, nil
	}
	raw := strings.TrimSpace(m.plugins.form.addInput.Value())
	if raw == "" {
		m.plugins.form.addErr = "Give a git URL or a local folder."
		return m, nil
	}
	m.plugins.form.addErr = ""
	m.plugins.busy = true
	m.plugins.notice = notice{text: "Fetching plugin…", busy: true}
	src := m.pluginSource
	return m, func() tea.Msg {
		pending, err := src.StartAdd(context.Background(), raw)
		return pluginAddPendingMsg{pending, err}
	}
}

func (m Model) pluginAddPending(msg pluginAddPendingMsg) (Model, tea.Cmd) {
	m.plugins.busy = false
	m.plugins.notice = notice{}
	if msg.err != nil {
		m.plugins.form.addErr = msg.err.Error()
		return m, nil
	}
	if m.tab != tabPlugins {
		m.plugins.notice = notice{text: "Add check finished: open Add again."}
		if msg.pending == nil {
			return m, nil
		}
		p := msg.pending
		return m, func() tea.Msg {
			_, _ = p.Decide(false)
			return nil
		}
	}
	declineCmd := m.abandonPending()
	m.plugins.pendingAdd = msg.pending
	m.plugins.editing = true
	m.plugins.detailOffset = 0
	m.plugins.form.blurAll()
	m.plugins.form.focus = pctlApprove
	return m, declineCmd
}

func (m Model) startPluginUpdate(name string) (Model, tea.Cmd) {
	if m.pluginSource == nil {
		return m, nil
	}
	m.plugins.busy = true
	m.plugins.notice = notice{text: "Checking " + name + " for updates…", busy: true}
	src := m.pluginSource
	return m, func() tea.Msg {
		pending, change, err := src.StartUpdate(context.Background(), name)
		return pluginUpdatePendingMsg{name, pending, change, err}
	}
}

func (m Model) pluginUpdatePending(msg pluginUpdatePendingMsg) (Model, tea.Cmd) {
	m.plugins.busy = false
	if msg.err != nil {
		m.plugins.notice = notice{text: "Couldn't update " + msg.name + ": " + msg.err.Error(), err: true}
		return m, nil
	}
	if msg.pending != nil {
		if m.tab != tabPlugins {
			p := msg.pending
			m.plugins.notice = notice{text: msg.name + ": update check finished: open Update again."}
			return m, func() tea.Msg {
				_, _ = p.Decide(false)
				return nil
			}
		}
		declineCmd := m.abandonPending()
		m.plugins.notice = notice{}
		m.plugins.pendingUpdate = msg.pending
		m.plugins.editing = true
		m.plugins.detailOffset = 0
		m.plugins.form.blurAll()
		m.plugins.form.focus = pctlApprove
		return m, declineCmd
	}
	if msg.change.Current {
		m.plugins.notice = notice{text: msg.name + " is up to date."}
		return m, nil
	}
	m.plugins.notice = notice{text: "Updated " + msg.name + "."}
	m.plugins.want = msg.name
	return m, m.loadPlugins()
}

func (m Model) decidePending(approve bool) (Model, tea.Cmd) {
	if pa := m.plugins.pendingAdd; pa != nil {
		m.plugins.pendingAdd = nil
		if !approve {
			m.plugins.editing = false
			m.plugins.notice = notice{text: "Not installed."}
			return m.showPlugin(m.plugins.selected), func() tea.Msg {
				_, _ = pa.Decide(false)
				return nil
			}
		}
		m.plugins.busy = true
		m.plugins.notice = notice{text: "Installing " + pa.Proposal.Manifest.Name + "…", busy: true}
		return m, func() tea.Msg {
			added, err := pa.Decide(true)
			return pluginAddedMsg{added, err}
		}
	}
	if pu := m.plugins.pendingUpdate; pu != nil {
		m.plugins.pendingUpdate = nil
		name := pu.Change.Name
		if !approve {
			m.plugins.editing = false
			m.plugins.notice = notice{text: "Update declined."}
			return m.showPlugin(m.plugins.selected), func() tea.Msg {
				_, _ = pu.Decide(false)
				return nil
			}
		}
		m.plugins.busy = true
		m.plugins.notice = notice{text: "Updating " + name + "…", busy: true}
		return m, func() tea.Msg {
			ch, err := pu.Decide(true)
			return pluginUpdatedMsg{name, ch, err}
		}
	}
	return m, nil
}

func (m Model) pluginAdded(msg pluginAddedMsg) (Model, tea.Cmd) {
	m.plugins.busy = false
	if msg.err != nil {
		m.plugins.notice = notice{text: "Couldn't install: " + msg.err.Error(), err: true}
		return m, nil
	}
	m.plugins.notice = notice{text: "Installed " + msg.plugin.Name + "."}
	m.plugins.want = msg.plugin.Name
	m.plugins.editing = false
	return m, m.loadPlugins()
}

func (m Model) pluginUpdated(msg pluginUpdatedMsg) (Model, tea.Cmd) {
	m.plugins.busy = false
	if msg.err != nil {
		m.plugins.notice = notice{text: "Couldn't update " + msg.name + ": " + msg.err.Error(), err: true}
		return m, nil
	}
	m.plugins.notice = notice{text: "Updated " + msg.name + "."}
	m.plugins.want = msg.name
	m.plugins.editing = false
	return m, m.loadPlugins()
}

func (m Model) togglePlugin(name string, enabled bool) tea.Cmd {
	if m.pluginSource == nil {
		return nil
	}
	src := m.pluginSource
	return func() tea.Msg {
		return pluginToggledMsg{name, enabled, src.SetEnabled(context.Background(), name, enabled)}
	}
}

func (m Model) pluginToggled(msg pluginToggledMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.plugins.notice = notice{text: "Couldn't update " + msg.name + ": " + msg.err.Error(), err: true}
		return m, nil
	}
	if msg.enabled {
		m.plugins.notice = notice{text: "Enabled " + msg.name + "."}
	} else {
		m.plugins.notice = notice{text: "Disabled " + msg.name + "."}
	}
	m.plugins.want = msg.name
	return m, m.loadPlugins()
}

func (m Model) openRemoveConfirm(e source.PluginEntry) Model {
	text := []string{"Its folder and settings are deleted."}
	if e.Local {
		text = []string{"Unlinked from Tracks; its own folder stays."}
	}
	q := confirm.Question{
		Title:  "Remove " + e.Name + "?",
		Text:   text,
		Action: "Remove plugin",
	}
	cm := confirm.New(m.theme, q)
	w, h := m.confirmSize(q)
	updated, _ := cm.Update(tea.WindowSizeMsg{Width: w, Height: h})
	m.plugins.confirm = &pluginConfirm{name: e.Name, q: q, model: updated.(confirm.Model)}
	return m
}

func (m Model) confirmSize(q confirm.Question) (int, int) {
	w := q.Width()
	if m.width > 2 {
		w = min(w, m.width-2)
	}
	h := q.Height()
	if m.height > 2 {
		h = min(h, m.height-2)
	}
	return max(10, w), max(5, h)
}

func (m Model) confirmBox() (x, y, w, h int) {
	c := m.plugins.confirm
	w, h = m.confirmSize(c.q)
	return max(0, (m.width-w)/2), max(0, (m.height-h)/2), w, h
}

func (m Model) confirmMsg(msg tea.Msg) (Model, tea.Cmd) {
	c := m.plugins.confirm
	if c == nil {
		return m, nil
	}
	x, y, _, _ := m.confirmBox()
	switch ev := msg.(type) {
	case tea.MouseClickMsg:
		ev.X -= x
		ev.Y -= y
		msg = ev
	case tea.MouseMotionMsg:
		ev.X -= x
		ev.Y -= y
		msg = ev
	}
	updated, cmd := c.model.Update(msg)
	cm := updated.(confirm.Model)
	c.model = cm
	if cmd != nil {
		name := c.name
		m.plugins.confirm = nil
		if cm.Confirmed() {
			return m, m.removePlugin(name)
		}
	}
	return m, nil
}

func (m Model) removePlugin(name string) tea.Cmd {
	if m.pluginSource == nil {
		return nil
	}
	src := m.pluginSource
	return func() tea.Msg {
		return pluginRemovedMsg{name, src.Remove(context.Background(), name)}
	}
}

func (m Model) pluginRemoved(msg pluginRemovedMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.plugins.notice = notice{text: "Couldn't remove " + msg.name + ": " + msg.err.Error(), err: true}
		return m, nil
	}
	m.plugins.notice = notice{text: "Removed " + msg.name + "."}
	m.plugins.editing = false
	return m, m.loadPlugins()
}

func (m Model) savePluginSettings(then *pluginLeave) (Model, tea.Cmd) {
	p := &m.plugins
	if m.pluginSource == nil || p.selected < 0 || p.selected >= len(p.entries) {
		p.leaving = nil
		return m, nil
	}
	vals, bad := p.form.validate()
	if bad >= 0 {
		p.leaving = nil
		cmd := p.form.setFocus(pctlSetting + pluginControl(bad))
		return m.scrollPluginDetail(), cmd
	}
	src, name := m.pluginSource, p.entries[p.selected].Name
	return m, func() tea.Msg {
		return pluginSettingsSavedMsg{name, src.SaveSettings(context.Background(), name, vals), then}
	}
}

func (m Model) pluginSettingsSaved(msg pluginSettingsSavedMsg) (Model, tea.Cmd) {
	p := &m.plugins
	p.leaving = nil
	if msg.err != nil {
		var se plugin.SettingError
		if errors.As(msg.err, &se) {
			for i := range p.form.settings {
				if p.form.settings[i].schema.Name == se.Name {
					p.form.settings[i].err = se.Message
					cmd := p.form.setFocus(pctlSetting + pluginControl(i))
					return m.scrollPluginDetail(), cmd
				}
			}
		}
		p.notice = notice{text: "Couldn't save settings: " + msg.err.Error(), err: true}
		if p.form.focus == pctlPromptSave || p.form.focus == pctlPromptDiscard || p.form.focus == pctlPromptCancel {
			cmd := p.form.setFocus(pctlSaveSettings)
			return m.scrollPluginDetail(), cmd
		}
		return m, nil
	}
	p.notice = notice{text: "Saved " + msg.name + " settings."}
	p.want = msg.name
	if msg.then != nil {
		next, cmd := m.pluginFollow(*msg.then)
		return next, tea.Batch(cmd, next.loadPlugins())
	}
	p.editing = false
	return m, m.loadPlugins()
}
