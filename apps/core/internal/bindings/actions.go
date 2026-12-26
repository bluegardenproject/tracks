package bindings

import (
	"fmt"
	"strings"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

// Inspect compiles the same graph used at launch, without reading provider
// data. Only the form values change; the static dependency graph cannot.
func Inspect(catalogue []protocol.Plugin, plugin protocol.Plugin) []protocol.WorkflowAction {
	var actions []protocol.WorkflowAction
	for _, c := range plugin.Contributions {
		if c.Kind != "workflow" || c.Exposure != "action" {
			continue
		}
		a := protocol.WorkflowAction{
			ID: c.ID, Digest: plugin.Digest, Title: c.Title, Inputs: c.Inputs, Engine: "claude",
			Permissions: c.Permissions,
		}
		values := map[string]string{}
		for name, field := range c.Inputs {
			switch field.Type {
			case "boolean":
				values[name] = "true"
			case "url":
				values[name] = "https://example.org"
				if len(c.Inputs) == 1 {
					a.Input, a.Label = name, field.Description
				}
			case "choice":
				values[name] = field.Choices[0]
			default:
				values[name] = "preview"
			}
		}
		p, err := Compile(catalogue, c.ID, values)
		if err != nil {
			a.Problem = err.Error()
			actions = append(actions, a)
			continue
		}
		var reads, reviews, gates int
		for _, s := range p.Plan.Steps {
			op := p.Operations[s.ID]
			line := s.ID + " · " + s.Target.ID + " ← " + op.Source
			switch op.kind {
			case readPR:
				reads++
			case reviewer:
				reviews++
			case approval:
				gates++
				line += " · human approval"
			}
			if op.When != "" {
				line += " · if " + op.When
			}
			if op.Retries == 1 {
				line += " · up to 1 retry"
			} else if op.Retries > 1 {
				line += fmt.Sprintf(" · up to %d retries", op.Retries)
			}
			if len(s.Needs) > 0 {
				line += " · after " + strings.Join(s.Needs, ", ")
			}
			a.Preview = append(a.Preview, line)
		}
		a.Access = "Read a GitHub PR and send its diff to Claude. Store findings locally. Never post."
		if reads != 1 || reviews != 1 || gates != 0 {
			a.Access = fmt.Sprintf("GitHub reads: %d · Send diffs to Claude: up to %d · Human approvals: %d · Local reports only.", reads, reviews, gates)
		}
		actions = append(actions, a)
	}
	return actions
}
