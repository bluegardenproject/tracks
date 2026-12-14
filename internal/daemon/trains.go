package daemon

import (
	"context"

	"github.com/bluegardenproject/tracks/internal/plugin"
	"github.com/bluegardenproject/tracks/internal/rpc"
	"github.com/bluegardenproject/tracks/internal/tracks"
)

// trainStart starts a plugin train on a track.
func (c Config) trainStart(ctx context.Context, call *rpc.Call) (any, error) {
	var p rpc.TrainStartParams
	if err := call.Decode(&p); err != nil {
		return nil, err
	}
	started, err := c.Tracks.StartTrain(ctx, tracks.TrainStartRequest{ID: p.ID, Kind: p.Kind, Task: p.Task, Title: p.Title, PR: p.PR})
	if err != nil {
		return nil, err
	}
	return rpc.TrainStartResult{Handle: started.Handle, Kind: started.Kind, Engine: started.Engine}, nil
}

// trainList lists a track's trains with their status.
func (c Config) trainList(ctx context.Context, call *rpc.Call) (any, error) {
	var p rpc.TrainListParams
	if err := call.Decode(&p); err != nil {
		return nil, err
	}
	trains, err := c.Tracks.Trains(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	out := rpc.TrainListResult{Trains: []rpc.Train{}}
	for _, t := range trains {
		out.Trains = append(out.Trains, rpc.Train{Handle: t.Handle, Label: t.Label(), Agent: t.Agent.Name(), Engine: t.Engine, Target: t.Target,
			Status: t.Status.Label, Outcome: t.Outcome.Label, StatusID: t.Status.ID, OutcomeID: t.Outcome.ID, Held: t.Held})
	}
	return out, nil
}

// trainEnd ends one of a track's trains.
func (c Config) trainEnd(ctx context.Context, call *rpc.Call) (any, error) {
	var p rpc.TrainEndParams
	if err := call.Decode(&p); err != nil {
		return nil, err
	}
	_, err := c.Tracks.EndTrain(ctx, p.ID, p.Handle)
	return nil, err
}

// signals are what a track's Platform shows under Signals.
func (c Config) signals(ctx context.Context, call *rpc.Call) (any, error) {
	var p rpc.TrainListParams
	if err := call.Decode(&p); err != nil {
		return nil, err
	}
	sig, err := c.Tracks.Signals(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	out := rpc.SignalsResult{PRs: []rpc.PRSignal{}, RelayNew: sig.RelayNew, Held: sig.Held}
	for _, pr := range sig.PRs {
		out.PRs = append(out.PRs, rpc.PRSignal{Index: pr.Index, PR: pr.PR, Action: pr.Action, URL: pr.URL, Sent: pr.Sent})
	}
	for _, w := range sig.Watching {
		out.Watching = append(out.Watching, rpc.WatchedPRSignal{PR: w.PR, URL: w.URL})
	}
	open, err := c.Tracks.Decisions(ctx, p.ID)
	for _, d := range open {
		out.Decisions = append(out.Decisions, rpc.DecisionSignal{Number: d.ID, Question: d.Question})
	}
	return out, err
}

// trainKinds lists the plugin trains a track can start.
func (c Config) trainKinds(ctx context.Context, _ *rpc.Call) (any, error) {
	kinds, err := c.Tracks.StartableTrains(ctx)
	if err != nil {
		return nil, err
	}
	out := rpc.TrainKindsResult{Kinds: []rpc.TrainKind{}}
	for _, k := range kinds {
		out.Kinds = append(out.Kinds, rpc.TrainKind{Name: k.Name, Plugin: k.Display, Lifecycle: k.Lifecycle, RequiresMCP: plugin.Servers(k.RequiresMCP)})
	}
	return out, nil
}

// trainHint answers the hook of a track's agent calling an MCP tool.
func (c Config) trainHint(ctx context.Context, call *rpc.Call) (any, error) {
	var p rpc.TrainHintParams
	if err := call.Decode(&p); err != nil {
		return nil, err
	}
	hint, err := c.Tracks.TrainHint(ctx, p.ID, p.Tool, p.Session, p.Agent)
	return rpc.TrainHintResult{Hint: hint}, err
}
