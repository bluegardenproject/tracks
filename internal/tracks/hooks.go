package tracks

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"

	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/hooks"
	"github.com/bluegardenproject/tracks/internal/side"
	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/track"
)

// agentSetup is what a track's agent starts with besides its prompt:
// its hooks, Tracks' MCP server, the token it knows the agent by and the
// file its first prompt is kept in, in the track's folder with the rest.
type agentSetup struct{ Hooks, MCPConfig, Token, PromptFile string }

// spec puts a in s.
func (a agentSetup) spec(s agents.Spec) agents.Spec {
	s.Hooks, s.MCPConfig, s.Token, s.PromptFile = a.Hooks, a.MCPConfig, a.Token, a.PromptFile
	return s
}

// installHooks writes t's hooks and Tracks' MCP server, and gives its
// agent a new token; nothing without a HooksDir. They run the tracks
// command in BinDir, which runs the daemon's build. The token counts
// once saveToken has kept it.
func (s *Service) installHooks(t track.Track) (agentSetup, error) {
	if s.HooksDir == "" {
		return agentSetup{}, nil
	}
	program := filepath.Join(s.BinDir, "tracks")
	command := hooks.Command(program, t.Engine, t.ID)
	dir := filepath.Join(s.HooksDir, t.ID)
	var h, mcp string
	var err error
	if side.Is(t) && t.Kind == track.Work {
		h, mcp, err = hooks.InstallSide(dir, t.Engine, command, s.Socket, program, worktreeFolders(t))
	} else {
		h, mcp, err = hooks.InstallAgent(dir, t.Engine, command, s.Socket, program)
	}
	if err != nil {
		return agentSetup{}, err
	}
	return agentSetup{Hooks: h, MCPConfig: mcp, Token: agents.NewToken(),
		PromptFile: filepath.Join(s.HooksDir, t.ID, "prompt.md")}, nil
}

// worktreeFolders are the folders track t's worktrees are in: each
// repo's worktree sits in a folder of the track's, which holds the ones
// added later too.
func worktreeFolders(t track.Track) []string {
	var out []string
	for _, r := range t.Repos {
		if r.Worktree == "" {
			continue
		}
		if dir := filepath.Dir(r.Worktree); !slices.Contains(out, dir) {
			out = append(out, dir)
		}
	}
	return out
}

// saveToken keeps a's token as the one of track id's agent, in place of
// the one its last session had.
func (s *Service) saveToken(ctx context.Context, id string, a agentSetup) error {
	if a.Token == "" {
		return nil
	}
	return s.Store.SetAgentToken(ctx, id, agents.HashToken(a.Token))
}

// AgentTrack is the track whose agent holds token: what tracks mcp
// shows the daemon.
func (s *Service) AgentTrack(ctx context.Context, token string) (string, error) {
	id, _, err := s.AgentIdentity(ctx, token)
	return id, err
}

// AgentIdentity is the track and holder ("" for the track's own agent,
// or a train's handle) that holds token.
func (s *Service) AgentIdentity(ctx context.Context, token string) (string, string, error) {
	if token == "" {
		return "", "", Problem("No agent token: tracks mcp runs in an agent Tracks started.")
	}
	id, holder, err := s.Store.AgentIdentity(ctx, agents.HashToken(token))
	if errors.Is(err, store.ErrNotFound) {
		return "", "", Problem("Tracks doesn't know this agent's token: its track ended or its agent restarted.")
	}
	return id, holder, err
}

// removeHooks removes track id's hooks.
func (s *Service) removeHooks(id string) {
	if s.HooksDir != "" {
		_ = os.RemoveAll(filepath.Join(s.HooksDir, id))
	}
}
