package core

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/bluegardenproject/tracks/apps/core/internal/plugin"
	"github.com/bluegardenproject/tracks/packages/protocol"
)

// Keep the dependency check and its write together across concurrent clients.
// Only plugin operations need the manifests; session polling reads compact refs.
func (c *service) plugins(req protocol.Request) (protocol.Reply, error) {
	var reply protocol.Reply
	if req.Dir != "" {
		if req.Op != "inspect_plugin" && req.Op != "install_plugin" || req.Name != "" {
			return reply, errors.New("specify a directory only to inspect or install a local plugin")
		}
	} else if req.Op == "install_plugin" {
		return reply, errors.New("install requires a local plugin directory")
	}
	c.pluginsMu.Lock()
	defer c.pluginsMu.Unlock()
	sources, err := c.db.PluginSources()
	if err != nil {
		return reply, err
	}
	items, err := plugin.Snapshots(sources, req.Dir)
	if err != nil {
		return reply, err
	}
	if req.Dir != "" {
		candidate := items[0]
		if req.Op == "inspect_plugin" {
			return protocol.Reply{Plugin: &candidate.Plugin}, nil
		}
		if candidate.Digest != req.Digest {
			return reply, errors.New("inspect the current plugin and dependencies before installing")
		}
		return reply, c.db.InstallPlugin(candidate.PluginRef, candidate.Source)
	}
	if req.Op == "plugin_catalogue" {
		st, err := c.station(req.StationID)
		if err != nil {
			return reply, err
		}
		reply.StationID = st.ID
		for _, p := range items {
			if slices.Contains(st.Plugins, p.Name) {
				reply.Plugins = append(reply.Plugins, p.Plugin)
			}
		}
		return reply, nil
	}
	i := slices.IndexFunc(items, func(p plugin.Snapshot) bool { return p.Name == req.Name })
	if i < 0 {
		return reply, fmt.Errorf("unknown plugin %q", req.Name)
	}
	p := items[i].Plugin
	if req.Op == "inspect_plugin" {
		return protocol.Reply{Plugin: &p}, nil
	}
	if p.Digest != req.Digest {
		return reply, errors.New("plugin changed or digest missing; inspect it again")
	}
	if req.Op == "remove_plugin" {
		for _, other := range items {
			if other.Requires[p.Name] != "" {
				return reply, fmt.Errorf("remove %s first; it requires %s", other.Name, p.Name)
			}
		}
		return reply, c.db.RemovePlugin(p.Name)
	}
	st, err := c.station(req.StationID)
	if err != nil {
		return reply, err
	}
	switch req.Op {
	case "enable_plugin":
		for _, dep := range slices.Sorted(maps.Keys(p.Requires)) {
			if !slices.Contains(st.Plugins, dep) {
				return reply, fmt.Errorf("enable %s in %s first; %s requires it", dep, st.Name, p.Name)
			}
		}
	case "disable_plugin":
		for _, other := range items {
			if other.Requires[p.Name] != "" && slices.Contains(st.Plugins, other.Name) {
				return reply, fmt.Errorf("disable %s in %s first; it requires %s", other.Name, st.Name, p.Name)
			}
		}
	default:
		return reply, errors.New("unknown plugin operation")
	}
	return reply, c.db.SetPlugin(st.ID, p.Name, req.Op == "enable_plugin")
}
