package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/bluegardenproject/tracks/apps/core/internal/bindings"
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
		return reply, c.db.InstallPlugin(candidate, "")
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
		var catalogue []protocol.Plugin
		for _, item := range items {
			catalogue = append(catalogue, item.Plugin)
		}
		return protocol.Reply{Plugin: &p, Actions: bindings.Inspect(catalogue, p)}, nil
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
	err = c.db.SetPlugin(st.ID, p.Name, req.Op == "enable_plugin")
	if err == nil && req.Op == "disable_plugin" {
		for _, a := range st.Actions {
			if a.Digest == p.Digest {
				c.cancelGrant(a.Grant)
			}
		}
	}
	return reply, err
}

func (c *service) discovery(station string) ([]string, error) {
	r, err := c.plugins(protocol.Request{Op: "plugin_catalogue", StationID: station})
	if err != nil {
		return nil, err
	}
	// Only identifiers and kinds, never manifest prose, approvals or credentials.
	kinds := map[string]string{}
	for _, p := range r.Plugins {
		for _, target := range p.Contributions {
			kinds[target.ID] = target.Kind
		}
	}
	data, err := json.Marshal(kinds)
	if err != nil {
		return nil, err
	}
	env := []string{"TRACKS_STATION_ID=" + r.StationID}
	if len(data) <= 16<<10 {
		env = append(env, "TRACKS_PLUGIN_CATALOGUE="+string(data))
	}
	return env, nil
}

func (c *service) updateTarget(req protocol.Request) (protocol.PluginRef, error) {
	settings, err := c.db.Settings()
	if err != nil {
		return protocol.PluginRef{}, err
	}
	for _, ref := range settings.Plugins {
		if ref.Name != req.Name || ref.Digest != req.PreviousDigest {
			continue
		}
		oldRepo, _, _ := strings.Cut(ref.Git, "#")
		newRepo, _, _ := strings.Cut(req.Git, "#")
		if ref.Git == "" || oldRepo != newRepo {
			return protocol.PluginRef{}, errors.New("updates must use the same Git repository")
		}
		return ref, nil
	}
	return protocol.PluginRef{}, errors.New("installed plugin changed; inspect it again")
}

func (c *service) gitPlugin(req protocol.Request) (protocol.Reply, error) {
	var reply protocol.Reply
	updating := req.Name != ""
	if req.Op != "inspect_git_plugin" && req.Digest == "" {
		return reply, errors.New("inspect the Git plugin first and supply its digest")
	}
	if req.Dir != "" || req.Git == "" || updating != (req.PreviousDigest != "") ||
		req.Op == "install_git_plugin" && updating || req.Op == "update_git_plugin" && !updating {
		return reply, errors.New("provide a Git source; only updates require name and previous_digest")
	}
	if updating {
		c.pluginsMu.Lock()
		_, err := c.updateTarget(req)
		c.pluginsMu.Unlock()
		if err != nil {
			return reply, err
		}
	}
	// A slow remote must not block local discovery or Station changes.
	src, err := plugin.Fetch(req.Git)
	if err != nil {
		return reply, err
	}
	c.pluginsMu.Lock()
	defer c.pluginsMu.Unlock()
	var current protocol.PluginRef
	if updating {
		current, err = c.updateTarget(req)
		if err != nil {
			return reply, err
		}
	}
	sources, err := c.db.PluginSources()
	if err != nil {
		return reply, err
	}
	candidate, err := plugin.GitCandidate(sources, src, req.Name)
	if err != nil {
		return reply, err
	}
	if updating && !plugin.Newer(candidate.Version, current.Version) {
		return reply, fmt.Errorf("no newer version: installed %s, found %s", current.Version, candidate.Version)
	}
	if req.Op == "inspect_git_plugin" {
		return protocol.Reply{Plugin: &candidate.Plugin}, nil
	}
	if candidate.Digest != req.Digest {
		return reply, errors.New("inspect the current Git commit and dependencies before applying")
	}
	return reply, c.db.InstallPlugin(candidate, req.PreviousDigest)
}
