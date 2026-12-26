// Package bindings connects declared leaf contracts to trusted implementations.
// Plugins compose those contracts; no workflow or plugin-provided code runs here.
package bindings

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/bluegardenproject/tracks/apps/core/internal/prreview"
	"github.com/bluegardenproject/tracks/apps/core/internal/workflow"
	"github.com/bluegardenproject/tracks/packages/protocol"
)

const (
	readPR   = "github/read-pr"
	reviewer = "github/reviewer"
	approval = "human.approve"
)

type Operation struct {
	kind    string
	Source  string
	When    string
	Retries int
	Outputs []string
}

type Program struct {
	Plan       workflow.Plan
	Operations map[string]Operation
}

func (op Operation) Invoke(ctx context.Context, agent protocol.Agent, in map[string]string, ref string) (map[string]string, string, error) {
	switch op.kind {
	case readPR:
		diff, rev, err := prreview.Fetch(ctx, in["url"], ref)
		return map[string]string{"change": diff}, rev, err
	case reviewer:
		text, err := prreview.Analyze(ctx, agent, in["change"])
		return map[string]string{"findings": text}, "", err
	case approval:
		return nil, "", workflow.ErrPending
	default:
		return nil, "", errors.New("no implementation for this step")
	}
}

func (op Operation) Evidence(out map[string]string) string {
	if op.kind == reviewer {
		return out["findings"]
	}
	return ""
}

func (op Operation) IsRead() bool { return op.kind == readPR }

func (op Operation) Skip(inputs map[string]string) bool {
	return op.When != "" && inputs[op.When] != "true"
}

func (p Program) Subjects(inputs map[string]string) (map[string]string, error) {
	subjects := map[string]string{}
	for _, s := range p.Plan.Steps {
		op := p.Operations[s.ID]
		if op.IsRead() {
			url := inputs[strings.TrimPrefix(op.Source, "inputs.")]
			if err := prreview.ValidateURL(url); err != nil {
				return nil, fmt.Errorf("%s: %w", op.Source, err)
			}
			subjects[s.ID] = url
		}
	}
	return subjects, nil
}

// Match exact input, output and permission signatures. Track origins across
// nested calls so a plugin cannot export a diff or substitute text for evidence.
func bind(step workflow.Step, previous map[string]Operation) (Operation, error) {
	c := step.Target
	matches := func(kind, perm, in, it, out, ot string) bool {
		return c.Kind == kind && slices.Equal(c.Permissions, []string{perm}) &&
			len(c.Inputs) == 1 && c.Inputs[in].Type == it && !c.Inputs[in].Optional &&
			len(c.Outputs) == 1 && c.Outputs[out].Type == ot
	}
	producer := func(input, key, kind string) (string, bool) {
		path, field, ok := strings.Cut(step.Sources[input], ".")
		return path, ok && field == key && previous[path].kind == kind
	}
	switch {
	case c.ID == readPR && matches("capability", "github.pull-requests.read", "url", "url", "change", "text"):
		if source := step.Sources["url"]; strings.HasPrefix(source, "inputs.") {
			return Operation{kind: readPR, Source: source}, nil
		}
	case c.ID == reviewer && matches("specialist", "agent.invoke", "change", "text", "findings", "text"):
		if path, ok := producer("change", "change", readPR); ok {
			return Operation{kind: reviewer, Source: path}, nil
		}
	case matches("gate", approval, "report", "text", "passed", "boolean"):
		if path, ok := producer("report", "findings", reviewer); ok {
			return Operation{kind: approval, Source: path}, nil
		}
	}
	return Operation{}, fmt.Errorf("%s: unsupported contract or data source for %s", step.ID, c.ID)
}

func Compile(catalogue []protocol.Plugin, id string, inputs map[string]string) (Program, error) {
	plan, err := workflow.Compile(catalogue, id, inputs)
	if err != nil {
		return Program{}, err
	}
	// Bound aggregate provider calls, retained reports and the per-poll summary.
	if len(plan.Steps) > 32 {
		return Program{}, errors.New("at most 32 operations per run")
	}
	decls := map[string]protocol.Contribution{}
	for _, p := range catalogue {
		for _, c := range p.Contributions {
			decls[c.ID] = c
		}
	}
	ops := map[string]Operation{}
	reviews := 0
	requiredReview := false
	for _, s := range plan.Steps {
		op, err := bind(s, ops)
		if err != nil {
			return Program{}, err
		}
		for _, dep := range s.Needs {
			if ops[dep].kind == approval {
				return Program{}, fmt.Errorf("%s: human approval must be a final step", dep)
			}
			if ops[dep].When != "" {
				return Program{}, fmt.Errorf("%s: conditional operations cannot have dependents", dep)
			}
		}
		when, retries, err := controls(decls, id, s.ID)
		if err != nil {
			return Program{}, err
		}
		if retries < 0 || retries > 2 || retries != 0 && !op.IsRead() {
			return Program{}, fmt.Errorf("%s: only read operations can retry, at most twice", s.ID)
		}
		if when != "" && (op.kind == approval || decls[id].Inputs[when].Type != "boolean" || decls[id].Inputs[when].Optional) {
			return Program{}, fmt.Errorf("%s: invalid condition", s.ID)
		}
		op.When, op.Retries = when, retries
		if op.kind == reviewer {
			reviews++
			requiredReview = requiredReview || when == ""
		}
		ops[s.ID] = op
	}
	if !requiredReview || reviews > 8 {
		return Program{}, errors.New("expected at least one unconditional review and at most eight reviews")
	}
	outputs := plan.OutputSources()
	if len(outputs) > 32 {
		return Program{}, errors.New("at most 32 workflow results")
	}
	for _, key := range slices.Sorted(maps.Keys(outputs)) {
		path, _, _ := strings.Cut(outputs[key], ".")
		op := ops[path]
		if op.kind != approval && op.kind != reviewer {
			return Program{}, fmt.Errorf("%s: cannot export a raw provider result", key)
		}
		if op.When != "" || len(op.Outputs) != 0 {
			return Program{}, fmt.Errorf("%s: results need distinct, unconditional sources", key)
		}
		op.Outputs = append(op.Outputs, key)
		ops[path] = op
	}
	return Program{Plan: plan, Operations: ops}, nil
}

// Resolve a nested condition to the original form field. A gate result
// cannot be used as a substitute for an explicit user selection.
func controls(decls map[string]protocol.Contribution, id, path string) (string, int, error) {
	var calls []protocol.PluginStep
	for _, part := range strings.Split(path, "/") {
		c := decls[id]
		i := slices.IndexFunc(c.Steps, func(s protocol.PluginStep) bool { return s.ID == part })
		if i < 0 {
			return "", 0, fmt.Errorf("unknown step %s", path)
		}
		s := c.Steps[i]
		calls = append(calls, s)
		id = s.Uses
	}
	leaf := calls[len(calls)-1]
	ref := leaf.When
	if ref == "" {
		return "", leaf.Retries, nil
	}
	for i := len(calls) - 2; i >= 0; i-- {
		ref = calls[i].With[strings.TrimPrefix(ref, "inputs.")]
		if !strings.HasPrefix(ref, "inputs.") {
			return "", 0, fmt.Errorf("%s: condition requires a workflow input", path)
		}
	}
	return strings.TrimPrefix(ref, "inputs."), leaf.Retries, nil
}
