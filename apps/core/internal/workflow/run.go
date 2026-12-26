package workflow

import (
	"context"
	"errors"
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

// Run invokes each step once, in plan order and one at a time, and returns the
// action's declared outputs. invoke gets a private copy of the step and of its
// resolved inputs: the declared ones that have a value, defaults included.
// It must return exactly the target's declared outputs.
//
// Run stops at the first failure: a cancelled context (checked before each step
// and after each invocation), an invocation error, an output that is missing,
// undeclared or ill-typed, or a gate whose passed output is false. Nothing is
// retried and no partial outputs are returned. An invocation error is reachable
// through errors.Is and errors.As but isn't part of the message.
//
// An invocation may return ErrSkip or ErrPending where they are allowed; see
// RunParallel.
func (p Plan) Run(ctx context.Context, invoke func(context.Context, Step, map[string]string) (map[string]string, error)) (map[string]string, error) {
	return p.execute(ctx, 1, invoke)
}

// RunParallel is Run with up to limit invocations in flight. A step starts once
// every step in its Needs has finished, lowest plan position first, and gets the
// same private copies as in Run. With a limit of 1 it behaves exactly like Run.
//
// The first failure, or a cancelled context, cancels the context given to the
// invocations in flight and starts nothing more. RunParallel returns once every
// invocation has returned, with the first real failure: an error from a
// sibling that merely saw the cancellation never replaces it. A panic in an
// invocation is raised again in the caller after that wait.
//
// An invocation may return ErrSkip to skip an optional operation, only when the
// step isn't a gate and neither another step nor an action output uses it. It may
// return ErrPending for a gate that waits for a human, only when no other step
// waits for that gate. Other work goes on, and if nothing fails RunParallel then
// returns ErrPending and no outputs. In any other case the result is a step failure.
func (p Plan) RunParallel(ctx context.Context, limit int, invoke func(context.Context, Step, map[string]string) (map[string]string, error)) (map[string]string, error) {
	if limit < 1 {
		return nil, errors.New("run needs a limit of at least 1")
	}
	return p.execute(ctx, limit, invoke)
}

// OutputSources maps each declared output of the action to the leaf output that
// provides it, as "<leaf ID>.<output>". The result is the caller's to change.
func (p Plan) OutputSources() map[string]string {
	sources := map[string]string{}
	if !p.compiled() {
		return sources
	}
	for name, r := range p.prog.outputs {
		sources[name] = p.prog.leaves[r.leaf].id + "." + r.name
	}
	return sources
}

// step returns a private copy of leaf i as a Step.
func (g *program) step(i int) Step {
	l := &g.leaves[i]
	s := Step{ID: l.id, Target: clone(l.target), Sources: maps.Clone(l.sources)}
	for _, j := range l.needs {
		s.Needs = append(s.Needs, g.leaves[j].id)
	}
	return s
}

// sources names the producer of each bound input of leaf i.
func (g *program) sources(i int) map[string]string {
	l := &g.leaves[i]
	if len(l.roots)+len(l.refs) == 0 {
		return nil
	}
	sources := make(map[string]string, len(l.roots)+len(l.refs))
	for name, key := range l.roots {
		sources[name] = "inputs." + key
	}
	for name, r := range l.refs {
		sources[name] = g.leaves[r.leaf].id + "." + r.name
	}
	return sources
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
