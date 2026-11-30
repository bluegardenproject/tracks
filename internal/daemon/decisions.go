package daemon

import (
	"context"
	"errors"

	"github.com/bluegardenproject/tracks/internal/decision"
	"github.com/bluegardenproject/tracks/internal/procs"
	"github.com/bluegardenproject/tracks/internal/rpc"
	"github.com/bluegardenproject/tracks/internal/tmux"
	"github.com/bluegardenproject/tracks/internal/tracks"
)

// UI is what tells Tracks' UI from an agent calling the daemon: the
// Tracks tmux server, its panes, and the processes above a caller.
type UI interface {
	ServerPID() (int, error)
	ListAllPanes() ([]tmux.Pane, error)
	Ancestors(ctx context.Context, pid int) ([]int, error)
}

// TmuxUI is UI on the Tracks tmux server and ps.
type TmuxUI struct{ Tmux *tmux.Client }

func (u TmuxUI) ServerPID() (int, error)            { return u.Tmux.ServerPID() }
func (u TmuxUI) ListAllPanes() ([]tmux.Pane, error) { return u.Tmux.ListAllPanes() }

// Ancestors is pid and the processes above it.
func (u TmuxUI) Ancestors(ctx context.Context, pid int) ([]int, error) {
	s, err := procs.Parents(ctx)
	if err != nil {
		return nil, err
	}
	return s.Ancestors(pid), nil
}

// The decision inbox's calls: the agent's asks and withdrawals, the
// Relay Station's list and answers.

func (c Config) decide(ctx context.Context, call *rpc.Call) (any, error) {
	var p rpc.DecideParams
	if err := call.Decode(&p); err != nil {
		return nil, err
	}
	d, err := c.Tracks.Decide(ctx, p.ID, p.Request)
	if err != nil {
		return nil, err
	}
	return rpc.DecisionsResult{Decisions: []decision.Decision{d}}, nil
}

func (c Config) decideWithdraw(ctx context.Context, call *rpc.Call) (any, error) {
	var p rpc.DecisionParams
	if err := call.Decode(&p); err != nil {
		return nil, err
	}
	return nil, c.Tracks.WithdrawDecision(ctx, p.ID, p.Number)
}

func (c Config) decisions(ctx context.Context, call *rpc.Call) (any, error) {
	var p rpc.DecisionParams
	if err := call.Decode(&p); err != nil {
		return nil, err
	}
	ds, err := c.Tracks.Decisions(ctx, p.ID)
	if ds == nil {
		ds = []decision.Decision{}
	}
	return rpc.DecisionsResult{Decisions: ds}, err
}

// decisionAnswer takes the user's answer, from the Relay Station alone:
// a caller that isn't Tracks' UI is refused (fromUI).
func (c Config) decisionAnswer(ctx context.Context, call *rpc.Call) (any, error) {
	var p rpc.DecisionAnswerParams
	if err := call.Decode(&p); err != nil {
		return nil, err
	}
	if err := c.fromUI(ctx, call); err != nil {
		c.Log.Printf("refused an answer to decision #%d from process %d: %v", p.Number, call.Peer, err)
		return nil, tracks.Problem("Only the user answers a decision, in the Relay Station.")
	}
	_, err := c.Tracks.AnswerDecision(ctx, p.ID, p.Number, p.Answer)
	return nil, err
}

// fromUI says whether call came from Tracks' UI, nil when it did
// (decision.CheckCaller); without a UI to ask, nothing did.
func (c Config) fromUI(ctx context.Context, call *rpc.Call) error {
	if c.UI == nil || call.Token != "" || call.Peer <= 0 {
		return decision.ErrNotUI
	}
	server, err := c.UI.ServerPID()
	if err != nil {
		return errors.Join(decision.ErrNotUI, err)
	}
	panes, err := c.UI.ListAllPanes()
	if err != nil {
		return errors.Join(decision.ErrNotUI, err)
	}
	chain, err := c.UI.Ancestors(ctx, call.Peer)
	if err != nil {
		return errors.Join(decision.ErrNotUI, err)
	}
	pids := make(map[int]bool, len(panes))
	for _, p := range panes {
		pids[p.PID] = true
	}
	return decision.CheckCaller(decision.Caller{Token: call.Token, Chain: chain}, server, pids)
}
