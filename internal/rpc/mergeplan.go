package rpc

import (
	"context"

	"github.com/bluegardenproject/tracks/internal/mergeplan"
)

// The merge plan calls: proposing, resuming, cancelling and listing.
const (
	MergePlanPropose = "merge-plan-propose"
	MergePlanResume  = "merge-plan-resume"
	MergePlanCancel  = "merge-plan-cancel"
	MergePlanList    = "merge-plan-list"
)

// MergePlanProposeParams proposes a merge plan of PRs for track ID.
type MergePlanProposeParams struct {
	ID  string   `json:"id"`
	PRs []string `json:"prs"`
}

// MergePlanParams names merge plan Plan of track ID.
type MergePlanParams struct {
	ID   string `json:"id"`
	Plan int64  `json:"plan,omitempty"`
}

// MergePlansResult are merge plans, oldest first.
type MergePlansResult struct {
	Plans []mergeplan.Plan `json:"plans"`
}

// MergePlanPropose proposes a merge plan of prs for track id.
func (c Client) MergePlanPropose(ctx context.Context, id string, prs []string) (mergeplan.Plan, error) {
	var out MergePlansResult
	if err := c.Call(ctx, MergePlanPropose, MergePlanProposeParams{ID: id, PRs: prs}, &out, nil); err != nil || len(out.Plans) == 0 {
		return mergeplan.Plan{}, err
	}
	return out.Plans[0], nil
}

// MergePlanResume resumes stopped merge plan planID of track id.
func (c Client) MergePlanResume(ctx context.Context, id string, planID int64) (mergeplan.Plan, error) {
	var out MergePlansResult
	if err := c.Call(ctx, MergePlanResume, MergePlanParams{ID: id, Plan: planID}, &out, nil); err != nil || len(out.Plans) == 0 {
		return mergeplan.Plan{}, err
	}
	return out.Plans[0], nil
}

// MergePlanCancel cancels active merge plan planID of track id.
func (c Client) MergePlanCancel(ctx context.Context, id string, planID int64) (mergeplan.Plan, error) {
	var out MergePlansResult
	if err := c.Call(ctx, MergePlanCancel, MergePlanParams{ID: id, Plan: planID}, &out, nil); err != nil || len(out.Plans) == 0 {
		return mergeplan.Plan{}, err
	}
	return out.Plans[0], nil
}

// MergePlanList lists track id's merge plans, oldest first.
func (c Client) MergePlanList(ctx context.Context, id string) ([]mergeplan.Plan, error) {
	var out MergePlansResult
	return out.Plans, c.Call(ctx, MergePlanList, MergePlanParams{ID: id}, &out, nil)
}
