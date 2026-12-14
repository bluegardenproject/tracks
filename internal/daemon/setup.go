package daemon

import (
	"context"

	"github.com/bluegardenproject/tracks/internal/rpc"
	"github.com/bluegardenproject/tracks/internal/tracks"
)

func (c Config) setup(ctx context.Context, call *rpc.Call) (any, error) {
	var p rpc.SetupParams
	if err := call.Decode(&p); err != nil {
		return nil, err
	}
	var states []tracks.SetupRepo
	var err error
	if p.Wait {
		// Waiting ends with the caller: ctx is the server's.
		wait, cancel := context.WithCancel(ctx)
		defer cancel()
		go func() {
			select {
			case <-call.Gone:
				cancel()
			case <-wait.Done():
			}
		}()
		states, err = c.Tracks.WaitSetup(wait, p.ID)
	} else {
		states, err = c.Tracks.StartSetup(ctx, p.ID, p.Retry)
	}
	if err != nil {
		c.Log.Printf("setup of %s: %v", p.ID, err)
		return nil, err
	}
	return rpc.SetupResult{Repos: states}, nil
}

func (c Config) setupDone(ctx context.Context, call *rpc.Call) (any, error) {
	var p rpc.SetupDoneParams
	if err := call.Decode(&p); err != nil {
		return nil, err
	}
	if err := c.Tracks.FinishSetup(ctx, p.ID, p.Repo); err != nil {
		return nil, err
	}
	c.Log.Printf("setup of %s in %s done", p.Repo, p.ID)
	return nil, nil
}

func (c Config) check(ctx context.Context, call *rpc.Call) (any, error) {
	var p rpc.CheckParams
	if err := call.Decode(&p); err != nil {
		return nil, err
	}
	// Waiting ends with the caller, ctx being the server's; the check
	// under way runs on in its pane.
	wait, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		select {
		case <-call.Gone:
			cancel()
		case <-wait.Done():
		}
	}()
	results, err := c.Tracks.RunChecks(wait, p.ID, p.Name, p.Repo, p.Args)
	for _, r := range results {
		c.Log.Printf("check %s of %s in %s: %s (exit %d)", r.Name, r.Repo, p.ID, r.State, r.Code)
	}
	if err != nil {
		return nil, err
	}
	return rpc.CheckResult{Results: results}, nil
}

func (c Config) checks(ctx context.Context, call *rpc.Call) (any, error) {
	var p rpc.ChecksParams
	if err := call.Decode(&p); err != nil {
		return nil, err
	}
	checks, err := c.Tracks.ChecksIn(ctx, p.ID, p.Repo)
	if err != nil {
		return nil, err
	}
	return rpc.ChecksResult{Checks: checks}, nil
}
