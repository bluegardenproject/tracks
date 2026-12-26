package main

import (
	"maps"
	"slices"
	"strings"

	"github.com/bluegardenproject/tracks/internal/ui/widget"
	"github.com/bluegardenproject/tracks/packages/protocol"
	"github.com/charmbracelet/x/ansi"
)

func supportsPlugins(ops []string) bool {
	for _, op := range []string{"inspect_plugin", "install_plugin", "remove_plugin", "enable_plugin", "disable_plugin"} {
		if !slices.Contains(ops, op) {
			return false
		}
	}
	return true
}

func (page *settingsPage) installedPlugin() *protocol.Plugin {
	if page.plugin == nil || page.dir != "" {
		return nil
	}
	if page.gitPreview {
		return page.previous
	}
	return page.plugin
}

func requested(p *protocol.Plugin) map[string]bool {
	access := map[string]bool{}
	for _, c := range p.Contributions {
		for _, perm := range c.Permissions {
			access[perm] = true
		}
	}
	return access
}

func (m *model) pluginRows(rows *menu, st protocol.Station) {
	p := m.settings.plugin
	if p == nil {
		rows.add("+ Install local plugin…", "", "local-plugin", "")
		if m.gitPlugins {
			rows.add("+ Install from Git…", "", "git-plugin", "")
		}
		for _, ref := range m.config.Plugins {
			mark := "[ ] "
			if slices.Contains(st.Plugins, ref.Name) {
				mark = "[✓] "
			}
			rows.add(mark+ref.Name, ref.Version, "inspect-plugin", ref.Name)
		}
		return
	}
	info := func(text string) {
		for _, line := range strings.Split(ansi.Hardwrap(text, m.width-6, true), "\n") {
			rows.add(line, "", "plugin-info", "")
		}
	}
	info(p.Name + "@" + p.Version)
	if p.Git != "" {
		info("Git · " + p.Git)
		info("Commit · " + p.Commit)
	}
	old := m.settings.previous
	switch {
	case m.settings.gitPreview && old != nil:
		info("Installed · " + old.Version + " · " + old.Commit)
		var enabled []string
		for _, station := range m.config.Stations {
			if slices.Contains(station.Plugins, p.Name) {
				enabled = append(enabled, station.Name)
			}
		}
		if len(enabled) > 0 {
			info("Disable before updating: " + strings.Join(enabled, ", "))
		} else {
			rows.add("Apply update…", "", "confirm-update", "")
		}
	case m.settings.gitPreview:
		rows.add("Install without enabling", "", "install_git_plugin", "")
	case m.settings.dir != "":
		rows.add("Install without enabling", "", "install_plugin", "")
	case slices.Contains(st.Plugins, p.Name):
		rows.add("Disable in "+st.Name, "", "disable_plugin", "")
		if m.workflows {
			for _, a := range m.settings.actions {
				if a.Problem != "" {
					info(a.ID + " · Unavailable: " + a.Problem)
				} else {
					info(a.ID + " · " + a.Access)
				}
				i := slices.IndexFunc(st.Actions, func(g protocol.WorkflowAction) bool { return g.ID == a.ID })
				if i >= 0 {
					rows.add("Revoke "+a.ID+"…", st.Actions[i].Provider, "revoke", st.Actions[i].Grant)
				} else if a.Problem == "" && st.Agent.Engine == a.Engine {
					rows.add("Approve "+a.ID+"…", "", "grant", a.ID)
				}
				if st.Agent.Engine != a.Engine {
					info("Requires Station engine: " + a.Engine)
				}
				for _, step := range a.Preview {
					info("  " + step)
				}
			}
		}
	default:
		rows.add("Enable in "+st.Name, "", "enable_plugin", "")
		rows.add("Remove from host…", "", "remove-plugin", "")
	}
	if p.Git != "" && !m.settings.gitPreview && m.gitPlugins {
		rows.add("Check for updates…", "", "git-update", "")
	}
	for _, name := range slices.Sorted(maps.Keys(p.Requires)) {
		status := "disabled"
		if slices.Contains(st.Plugins, name) {
			status = "enabled"
		}
		info("Requires " + name + "@" + p.Requires[name] + " · " + status)
	}
	access := requested(p)
	var before map[string]bool
	if old != nil {
		before = requested(old)
	}
	if len(access) == 0 {
		info("No permissions requested")
	} else {
		info("Requested access · approval per workflow")
		for _, perm := range slices.Sorted(maps.Keys(access)) {
			if before != nil && !before[perm] {
				info("+ " + perm + " · new")
			} else {
				info("  " + perm)
			}
		}
	}
	info("Contributions")
	for _, c := range p.Contributions {
		kind := c.Kind
		if c.Exposure == "action" {
			kind += " · action"
		}
		info(c.Title + " · " + kind)
		info("  " + c.Description)
	}
}

func (m *model) pluginAction(a action, st protocol.Station) bool {
	p := m.settings.plugin
	switch a.name {
	case "inspect-plugin":
		m.saveSetting(protocol.Request{Op: "inspect_plugin", Name: a.id})
	case "plugin-info":
	case "grant":
		m.menu = &menu{Picker: widget.NewPicker("Approve "+a.id+" in "+st.Name+"?", nil, -1)}
		m.menu.add("Cancel", "", "cancel", "")
		m.menu.add("Approve using gh authentication", "", "grant_workflow", a.id)
		m.menu.add("Configure 1Password reference…", "", "grant-ref", a.id)
	case "grant_workflow":
		m.saveSetting(protocol.Request{Op: a.name, StationID: st.ID, Name: a.id, Digest: p.Digest})
	case "revoke":
		m.menu = &menu{Picker: widget.NewPicker("Revoke access in "+st.Name+"?", nil, -1)}
		m.menu.add("Cancel", "", "cancel", "")
		m.menu.add("Revoke and cancel active runs", "", "revoke_workflow", a.id)
	case "revoke_workflow":
		for _, g := range st.Actions {
			if g.Grant == a.id {
				m.saveSetting(protocol.Request{Op: a.name, StationID: st.ID, Name: g.ID, Grant: g.Grant})
			}
		}
	case "remove-plugin":
		m.menu = &menu{Picker: widget.NewPicker("Remove "+p.Name+" from host?", nil, -1)}
		m.menu.add("Cancel", "", "cancel", "")
		m.menu.add("Remove plugin", "", "remove_plugin", "")
	case "install_plugin":
		m.saveSetting(protocol.Request{Op: a.name, Dir: m.settings.dir, Digest: p.Digest})
	case "install_git_plugin":
		m.saveSetting(protocol.Request{Op: a.name, Git: p.Git, Digest: p.Digest})
	case "confirm-update":
		m.menu = &menu{Picker: widget.NewPicker("Update "+p.Name+" to "+p.Version+"?", nil, -1)}
		m.menu.add("Cancel", "", "cancel", "")
		m.menu.add("Update without enabling", "", "update_git_plugin", "")
	case "update_git_plugin":
		m.saveSetting(protocol.Request{Op: a.name, Name: p.Name, Git: p.Git, Digest: p.Digest, PreviousDigest: m.settings.previous.Digest})
	case "remove_plugin":
		m.saveSetting(protocol.Request{Op: a.name, Name: p.Name, Digest: p.Digest})
	case "enable_plugin", "disable_plugin":
		m.saveSetting(protocol.Request{Op: a.name, StationID: st.ID, Name: p.Name, Digest: p.Digest})
	default:
		return false
	}
	return true
}
