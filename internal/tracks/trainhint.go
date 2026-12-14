package tracks

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/agents/claude"
	"github.com/bluegardenproject/tracks/internal/hooks"
	"github.com/bluegardenproject/tracks/internal/train"
)

// StartableTrains are the plugin trains a track can start now: those of
// the enabled, approved plugins, read live. The built-in reviewer is left
// out: tracks review starts it.
func (s *Service) StartableTrains(ctx context.Context) ([]train.Kind, error) {
	reg, err := s.TrainKinds(ctx)
	if err != nil {
		return nil, err
	}
	var out []train.Kind
	for _, k := range reg.All() {
		if !k.BuiltIn {
			out = append(out, k)
		}
	}
	return out, nil
}

// trainCovering is the first of kinds whose plugin requires the MCP
// server tool belongs to, and that server as the plugin names it. Tracks'
// own server is covered by none.
func trainCovering(tool string, kinds []train.Kind) (kind train.Kind, server string, ok bool) {
	if !strings.HasPrefix(tool, "mcp__") || strings.HasPrefix(tool, "mcp__"+hooks.MCPServer+"__") {
		return train.Kind{}, "", false
	}
	for _, k := range kinds {
		if k.BuiltIn {
			continue
		}
		for _, r := range k.RequiresMCP {
			if claude.ToolOfServer(r.Server, tool) {
				return k, r.Server, true
			}
		}
	}
	return train.Kind{}, "", false
}

// trainHintText is what a track's agent hears when it calls a tool of
// a server kind covers.
func trainHintText(kind train.Kind, server string) string {
	return fmt.Sprintf("The %s train covers %s: start it with train_start to keep the raw data out of your context.", kind.Name, server)
}

// hintLog remembers which hints each agent was given, so a server's is
// given once.
type hintLog struct {
	mu    sync.Mutex
	given map[string]map[string]bool
}

// first reports whether key is new for track id, and notes it.
func (l *hintLog) first(id, key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.given[id][key] {
		return false
	}
	if l.given == nil {
		l.given = map[string]map[string]bool{}
	}
	if l.given[id] == nil {
		l.given[id] = map[string]bool{}
	}
	l.given[id][key] = true
	return true
}

// forget drops what track id's agents were told.
func (l *hintLog) forget(id string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.given, id)
}

// TrainHint is the hint for the agent of track id, in session and, for a
// subagent, agent, calling tool: that a train covers the MCP server the
// tool belongs to. "" when none does, when the agent was told already
// (once per server and agent session), or when the track isn't open on an
// engine that takes the hint. The plugins are read on each call.
func (s *Service) TrainHint(ctx context.Context, id, tool, session, agent string) (string, error) {
	if !strings.HasPrefix(tool, "mcp__") {
		return "", nil
	}
	t, err := s.Store.Track(ctx, id)
	if err != nil || !t.Open() || t.Engine != agents.Claude.ID {
		return "", nil
	}
	kinds, err := s.StartableTrains(ctx)
	if err != nil {
		return "", err
	}
	kind, server, ok := trainCovering(tool, kinds)
	if !ok {
		return "", nil
	}
	key := session + "\x00" + agent + "\x00" + strings.ToLower(server)
	if !s.hints.first(id, key) {
		return "", nil
	}
	return trainHintText(kind, server), nil
}
