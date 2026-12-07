package tracksview

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/agents/claude"
	"github.com/bluegardenproject/tracks/internal/plugin"
	"github.com/bluegardenproject/tracks/internal/ui/source"
)

type pluginMCPState struct {
	checking, checked, skipped bool
	servers                    []agents.MCPServer
	err                        error
}

type pluginMCPMsg struct {
	engine  string
	skipped bool
	servers []agents.MCPServer
	err     error
}

type missingMCP struct {
	server  string
	engines []string
}

// checkPluginMCPs starts off-thread ListMCP checks for every engine
// needed by installed plugins with requires_mcp. When force is true,
// already-checked engines are re-checked while keeping their cached
// result visible until the fresh result arrives.
func (m Model) checkPluginMCPs(force bool) (Model, tea.Cmd) {
	if m.engineSource == nil {
		return m, nil
	}
	needed := map[string]bool{}
	for _, e := range m.plugins.entries {
		if len(requiredMCPs(e)) == 0 {
			continue
		}
		for _, id := range pluginEngines(e) {
			needed[id] = true
		}
	}
	if len(needed) == 0 {
		return m, nil
	}
	var cmds []tea.Cmd
	src := m.engineSource
	m.plugins.mcp = maps.Clone(m.plugins.mcp)
	for _, en := range agents.All {
		if !needed[en.ID] {
			continue
		}
		st := m.plugins.mcp[en.ID]
		if st.checking || (!force && st.checked) {
			continue
		}
		st.checking = true
		m.plugins.mcp[en.ID] = st
		en := en
		cmds = append(cmds, func() tea.Msg {
			s, err := src.Load()
			if err == nil && s.Get(en.ID) == nil {
				return pluginMCPMsg{engine: en.ID, skipped: true}
			}
			found, err := src.Check(context.Background(), en)
			if err != nil {
				if errors.Is(err, agents.ErrNotFound) {
					return pluginMCPMsg{engine: en.ID, skipped: true}
				}
				return pluginMCPMsg{engine: en.ID, err: err}
			}
			servers, err := src.MCP(context.Background(), found.Path)
			return pluginMCPMsg{engine: en.ID, servers: servers, err: err}
		})
	}
	return m, tea.Batch(cmds...)
}

func (m Model) setPluginMCP(msg pluginMCPMsg) Model {
	m.plugins.mcp = maps.Clone(m.plugins.mcp)
	m.plugins.mcp[msg.engine] = pluginMCPState{
		checked: true,
		skipped: msg.skipped,
		servers: msg.servers,
		err:     msg.err,
	}
	return m
}

func pluginEngines(e source.PluginEntry) []string {
	if len(e.Engines) > 0 {
		return e.Engines
	}
	return plugin.Engines
}

func requiredMCPs(e source.PluginEntry) []string {
	var out []string
	for _, c := range e.Approval.Components {
		for _, s := range c.RequiresMCP {
			if !slices.Contains(out, s) {
				out = append(out, s)
			}
		}
	}
	slices.Sort(out)
	return out
}

func (m Model) missingMCPs(e source.PluginEntry) (missing []missingMCP, checked bool, checking bool, errs []string) {
	req := requiredMCPs(e)
	if len(req) == 0 {
		return nil, false, false, nil
	}
	byServer := map[string][]string{}
	for _, id := range pluginEngines(e) {
		st, ok := m.plugins.mcp[id]
		if !ok || !st.checked {
			if ok && st.checking {
				checking = true
			}
			continue
		}
		if st.skipped {
			continue
		}
		if st.err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", id, st.err))
			continue
		}
		checked = true
		for _, srv := range req {
			if !slices.ContainsFunc(st.servers, func(s agents.MCPServer) bool { return claude.MatchMCPServer(srv, s) }) {
				byServer[srv] = append(byServer[srv], id)
			}
		}
	}
	for _, srv := range req {
		if engs := byServer[srv]; len(engs) > 0 {
			missing = append(missing, missingMCP{server: srv, engines: engs})
		}
	}
	return missing, checked, checking, errs
}
