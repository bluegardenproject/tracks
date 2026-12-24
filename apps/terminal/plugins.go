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

func (m *model) pluginRows(rows *menu, st protocol.Station) {
	p := m.settings.plugin
	if p == nil {
		rows.add("+ Install local plugin…", "", "local-plugin", "")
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
	switch {
	case m.settings.dir != "":
		rows.add("Install without enabling", "", "install_plugin", "")
	case slices.Contains(st.Plugins, p.Name):
		rows.add("Disable in "+st.Name, "", "disable_plugin", "")
	default:
		rows.add("Enable in "+st.Name, "", "enable_plugin", "")
		rows.add("Remove from host…", "", "remove-plugin", "")
	}
	for _, name := range slices.Sorted(maps.Keys(p.Requires)) {
		status := "disabled"
		if slices.Contains(st.Plugins, name) {
			status = "enabled"
		}
		info("Requires " + name + "@" + p.Requires[name] + " · " + status)
	}
	access := map[string]bool{}
	for _, c := range p.Contributions {
		for _, perm := range c.Permissions {
			access[perm] = true
		}
	}
	if len(access) == 0 {
		info("No permissions requested")
	} else {
		info("Requested access · not granted")
		for _, perm := range slices.Sorted(maps.Keys(access)) {
			info("  " + perm)
		}
	}
	info("Contributions · discovery only")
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
	case "remove-plugin":
		m.menu = &menu{Picker: widget.NewPicker("Remove "+p.Name+" from host?", nil, -1)}
		m.menu.add("Cancel", "", "cancel", "")
		m.menu.add("Remove plugin", "", "remove_plugin", "")
	case "install_plugin":
		m.saveSetting(protocol.Request{Op: a.name, Dir: m.settings.dir, Digest: p.Digest})
	case "remove_plugin":
		m.saveSetting(protocol.Request{Op: a.name, Name: p.Name, Digest: p.Digest})
	case "enable_plugin", "disable_plugin":
		m.saveSetting(protocol.Request{Op: a.name, StationID: st.ID, Name: p.Name, Digest: p.Digest})
	default:
		return false
	}
	return true
}
