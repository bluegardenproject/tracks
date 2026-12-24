package workflow

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strconv"
)

type stepError struct {
	id  string
	err error
}

func (e *stepError) Error() string        { return "step " + strconv.Quote(e.id) + " failed" }
func (e *stepError) Unwrap() error        { return e.err }
func (e *stepError) Is(target error) bool { return target == ErrStepFailed }

// Run invokes each step once, in order and one at a time, and returns the
// action's declared outputs. invoke gets a private copy of the step and of its
// resolved inputs: the declared ones that have a value, defaults included.
// It must return exactly the target's declared outputs.
//
// Run stops at the first failure: a cancelled context (checked before each step
// and after each invocation), an invocation error, an output that is missing,
// undeclared or ill-typed, or a gate whose passed output is false. Nothing is
// retried and no partial outputs are returned. An invocation error is reachable
// through errors.Is and errors.As but isn't part of the message.
func (p Plan) Run(ctx context.Context, invoke func(context.Context, Step, map[string]string) (map[string]string, error)) (map[string]string, error) {
	if !p.compiled() || invoke == nil {
		return nil, errors.New("run needs a plan from Compile and an invoke function")
	}
	leaves := p.prog.leaves
	results := make([]map[string]string, len(leaves))
	for i, l := range leaves {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("workflow stopped before step %q: %w", l.id, err)
		}
		inputs := maps.Clone(l.fixed)
		for name, r := range l.refs {
			v, ok := results[r.leaf][r.name]
			if !ok {
				return nil, fmt.Errorf("step %q: prerequisite output for input %s is unavailable", l.id, label(name))
			}
			inputs[name] = v
		}
		out, err := invoke(ctx, Step{ID: l.id, Target: clone(l.target)}, inputs)
		if cerr := ctx.Err(); cerr != nil {
			return nil, fmt.Errorf("workflow stopped at step %q: %w", l.id, cerr)
		}
		if err != nil {
			return nil, &stepError{id: l.id, err: err}
		}
		if err := checkOutputs(&l.target, out); err != nil {
			return nil, fmt.Errorf("%w: step %q: %v", ErrInvalidOutput, l.id, err)
		}
		if l.target.Kind == "gate" && out["passed"] != "true" {
			return nil, fmt.Errorf("%w: step %q", ErrGateFailed, l.id)
		}
		results[i] = maps.Clone(out)
	}
	outputs := make(map[string]string, len(p.prog.outputs))
	for name, r := range p.prog.outputs {
		outputs[name] = results[r.leaf][r.name]
	}
	return outputs, nil
}

// compiled reports whether Steps still matches what Compile produced.
func (p Plan) compiled() bool {
	if p.prog == nil || len(p.Steps) != len(p.prog.leaves) {
		return false
	}
	for i, s := range p.Steps {
		if s.ID != p.prog.leaves[i].id || s.Target.ID != p.prog.leaves[i].target.ID {
			return false
		}
	}
	return true
}
