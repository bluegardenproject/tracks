package daemon

import (
	"context"

	"github.com/bluegardenproject/tracks/internal/mergeplan"
	"github.com/bluegardenproject/tracks/internal/rpc"
)

func (c Config) mergePlanPropose(ctx context.Context, call *rpc.Call) (any, error) {
	var p rpc.MergePlanProposeParams
	if err := call.Decode(&p); err != nil {
		return nil, err
	}
	plan, err := c.Tracks.ProposeMergePlan(ctx, p.ID, p.PRs)
	if err != nil {
		return nil, err
	}
	return rpc.MergePlansResult{Plans: []mergeplan.Plan{plan}}, nil
}

func (c Config) mergePlanResume(ctx context.Context, call *rpc.Call) (any, error) {
	var p rpc.MergePlanParams
	if err := call.Decode(&p); err != nil {
		return nil, err
	}
	plan, err := c.Tracks.ResumeMergePlan(ctx, p.ID, p.Plan)
	if err != nil {
		return nil, err
	}
	return rpc.MergePlansResult{Plans: []mergeplan.Plan{plan}}, nil
}

func (c Config) mergePlanCancel(ctx context.Context, call *rpc.Call) (any, error) {
	var p rpc.MergePlanParams
	if err := call.Decode(&p); err != nil {
		return nil, err
	}
	byUser := c.fromUI(ctx, call) == nil
	plan, err := c.Tracks.CancelMergePlan(ctx, p.ID, p.Plan, byUser)
	if err != nil {
		return nil, err
	}
	return rpc.MergePlansResult{Plans: []mergeplan.Plan{plan}}, nil
}

func (c Config) mergePlanList(ctx context.Context, call *rpc.Call) (any, error) {
	var p rpc.MergePlanParams
	if err := call.Decode(&p); err != nil {
		return nil, err
	}
	plans, err := c.Tracks.MergePlans(ctx, p.ID)
	if plans == nil {
		plans = []mergeplan.Plan{}
	}
	return rpc.MergePlansResult{Plans: plans}, err
}
