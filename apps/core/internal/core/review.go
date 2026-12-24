package core

import (
	"context"
	"errors"
	"slices"

	"github.com/bluegardenproject/tracks/apps/core/internal/prreview"
	"github.com/bluegardenproject/tracks/apps/core/internal/workflow"
	"github.com/bluegardenproject/tracks/packages/protocol"
)

// Manifests provide wiring, never executable commands. Bind only the known
// signatures and data path: the diff may go to the reviewer, not to history.
func supportedActions(p protocol.Plugin) []protocol.WorkflowAction {
	if p.Name != "github" {
		return nil
	}
	var fetch, review protocol.Contribution
	for _, c := range p.Contributions {
		switch c.ID {
		case "github/read-pr":
			fetch = c
		case "github/reviewer":
			review = c
		}
	}
	leaf := func(c protocol.Contribution, kind, permission, input, typ, output string) bool {
		return c.Kind == kind && slices.Equal(c.Permissions, []string{permission}) &&
			len(c.Inputs) == 1 && c.Inputs[input].Type == typ && !c.Inputs[input].Optional &&
			len(c.Outputs) == 1 && c.Outputs[output].Type == "text"
	}
	if !leaf(fetch, "capability", "github.pull-requests.read", "url", "url", "change") ||
		!leaf(review, "specialist", "agent.invoke", "change", "text", "findings") {
		return nil
	}
	var actions []protocol.WorkflowAction
	for _, c := range p.Contributions {
		if c.Kind != "workflow" || c.Exposure != "action" || len(c.Steps) != 2 ||
			len(c.Inputs) != 1 || len(c.Outputs) != 1 || c.Outputs["findings"].Type != "text" {
			continue
		}
		first, second := c.Steps[0], c.Steps[1]
		if second.Uses == fetch.ID {
			first, second = second, first
		}
		if first.Uses != fetch.ID || second.Uses != review.ID || second.With["change"] != first.ID+".change" ||
			c.Outputs["findings"].From != second.ID+".findings" {
			continue
		}
		for key, field := range c.Inputs {
			if field.Type == "url" && !field.Optional && first.With["url"] == "inputs."+key {
				actions = append(actions, protocol.WorkflowAction{
					ID: c.ID, Title: c.Title, Digest: p.Digest, Input: key, Label: field.Description,
					Engine: "claude", Access: "Read a GitHub PR and send its diff to Claude. Store findings locally. Never post.",
				})
			}
		}
	}
	return actions
}

func reviewStep(ctx context.Context, run *protocol.Run, step workflow.Step, inputs map[string]string, ref string) (map[string]string, error) {
	switch step.Target.ID {
	case "github/read-pr":
		change, revision, err := prreview.Fetch(ctx, inputs["url"], ref)
		run.Revision = revision
		return map[string]string{"change": change}, err
	case "github/reviewer":
		findings, err := prreview.Analyze(ctx, run.Agent, inputs["change"])
		return map[string]string{"findings": findings}, err
	default:
		return nil, errors.New("unsupported workflow step")
	}
}
