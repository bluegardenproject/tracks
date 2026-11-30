package rpc

import (
	"context"

	"github.com/bluegardenproject/tracks/internal/decision"
)

// The decision inbox's calls. Decide and DecideWithdraw are the track's
// agent's; Decisions and DecisionAnswer the Relay Station's, and the
// daemon answers DecisionAnswer only for Tracks' UI (decision.CheckCaller).
const (
	Decide         = "decide"
	DecideWithdraw = "decide-withdraw"
	Decisions      = "decisions"
	DecisionAnswer = "decision-answer"
)

// DecideParams is a decision track ID's agent asks the user.
type DecideParams struct {
	ID string `json:"id"`
	decision.Request
}

// DecisionParams names decision Number of track ID.
type DecisionParams struct {
	ID     string `json:"id"`
	Number int64  `json:"number"`
}

// DecisionAnswerParams is the user's answer to decision Number of track
// ID.
type DecisionAnswerParams struct {
	ID     string `json:"id"`
	Number int64  `json:"number"`
	decision.Answer
}

// DecisionsResult are decisions, oldest first.
type DecisionsResult struct {
	Decisions []decision.Decision `json:"decisions"`
}

// Decide asks the user r for track id's agent and returns the decision,
// open.
func (c Client) Decide(ctx context.Context, id string, r decision.Request) (decision.Decision, error) {
	var out DecisionsResult
	if err := c.Call(ctx, Decide, DecideParams{ID: id, Request: r}, &out, nil); err != nil || len(out.Decisions) == 0 {
		return decision.Decision{}, err
	}
	return out.Decisions[0], nil
}

// DecideWithdraw takes back decision number of track id.
func (c Client) DecideWithdraw(ctx context.Context, id string, number int64) error {
	return c.Call(ctx, DecideWithdraw, DecisionParams{ID: id, Number: number}, nil, nil)
}

// Decisions are track id's open decisions.
func (c Client) Decisions(ctx context.Context, id string) ([]decision.Decision, error) {
	var out DecisionsResult
	return out.Decisions, c.Call(ctx, Decisions, DecisionParams{ID: id}, &out, nil)
}

// DecisionAnswer is the user's answer a to decision number of track id.
func (c Client) DecisionAnswer(ctx context.Context, id string, number int64, a decision.Answer) error {
	return c.Call(ctx, DecisionAnswer, DecisionAnswerParams{ID: id, Number: number, Answer: a}, nil, nil)
}
