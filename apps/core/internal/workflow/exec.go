package workflow

import (
	"context"
	"errors"
	"fmt"
	"maps"
)

// finished is what a worker reports for one invocation.
type finished struct {
	i        int
	out      map[string]string
	err      error
	panicked bool
	panicVal any
}

// execute is the one executor behind Run and RunParallel. All bookkeeping
// happens in the calling goroutine; workers only call invoke and report.
func (p Plan) execute(ctx context.Context, limit int, invoke func(context.Context, Step, map[string]string) (map[string]string, error)) (map[string]string, error) {
	if !p.compiled() || invoke == nil {
		return nil, errors.New("run needs a plan from Compile and an invoke function")
	}
	prog := p.prog
	n := len(prog.leaves)
	waiting := make([]int, n)
	dependents := make([]int, n)
	followers := make([][]int, n)
	for i, l := range prog.leaves {
		waiting[i] = len(l.needs)
		for _, j := range l.needs {
			dependents[j]++
			followers[j] = append(followers[j], i)
		}
	}
	consumed := make([]bool, n)
	for _, r := range prog.outputs {
		consumed[r.leaf] = true
	}

	rctx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan finished, n)
	started := make([]bool, n)
	results := make([]map[string]string, n)
	var (
		running, settled int
		failure          error
		pending          bool
		crashed          bool
		crash            any
	)
	fail := func(err error) {
		if failure == nil {
			failure = err
		}
		cancel()
	}

	for {
		for failure == nil && !crashed && running < limit {
			next := -1
			for i := range n {
				if !started[i] && waiting[i] == 0 {
					next = i
					break
				}
			}
			if next < 0 {
				break
			}
			id := prog.leaves[next].id
			if err := ctx.Err(); err != nil {
				fail(fmt.Errorf("workflow stopped before step %q: %w", id, err))
				break
			}
			inputs := maps.Clone(prog.leaves[next].fixed)
			for name, r := range prog.leaves[next].refs {
				v, ok := results[r.leaf][r.name]
				if !ok {
					fail(fmt.Errorf("step %q: prerequisite output for input %s is unavailable", id, label(name)))
					break
				}
				inputs[name] = v
			}
			if failure != nil {
				break
			}
			started[next] = true
			running++
			go work(rctx, done, next, prog.step(next), inputs, invoke)
		}
		if running == 0 {
			break
		}
		r := <-done
		running--
		id := prog.leaves[r.i].id
		switch {
		case r.panicked:
			if !crashed {
				crashed, crash = true, r.panicVal
			}
			cancel()
		case failure != nil || crashed:
		case ctx.Err() != nil:
			fail(fmt.Errorf("workflow stopped at step %q: %w", id, ctx.Err()))
		default:
			skipped, wait, err := p.settle(r, dependents[r.i], consumed[r.i])
			if err != nil {
				fail(err)
				continue
			}
			settled++
			pending = pending || wait
			if skipped || wait {
				continue
			}
			results[r.i] = r.out
			for _, j := range followers[r.i] {
				waiting[j]--
			}
		}
	}

	switch {
	case crashed:
		panic(crash)
	case failure != nil:
		return nil, failure
	case pending:
		return nil, ErrPending
	case settled != n:
		return nil, errors.New("workflow stalled before every step finished")
	}
	outputs := make(map[string]string, len(prog.outputs))
	for name, r := range prog.outputs {
		outputs[name] = results[r.leaf][r.name]
	}
	return outputs, nil
}

func work(ctx context.Context, done chan<- finished, i int, step Step, inputs map[string]string, invoke func(context.Context, Step, map[string]string) (map[string]string, error)) {
	r := finished{i: i}
	defer func() {
		if v := recover(); v != nil {
			r.panicked, r.panicVal = true, v
		}
		done <- r
	}()
	out, err := invoke(ctx, step, inputs)
	r.out, r.err = maps.Clone(out), err
}

// settle judges one returned invocation. It reports whether the step was
// skipped or is waiting for a human; otherwise its outputs are checked.
func (p Plan) settle(r finished, dependents int, consumed bool) (skipped, waiting bool, err error) {
	l := &p.prog.leaves[r.i]
	gate := l.target.Kind == "gate"
	switch {
	case errors.Is(r.err, ErrSkip):
		if gate || dependents > 0 || consumed {
			return false, false, fmt.Errorf("%w: step %q returned ErrSkip, which only a step that isn't a gate and that nothing uses may do", ErrStepFailed, l.id)
		}
		return true, false, nil
	case errors.Is(r.err, ErrPending):
		if !gate || dependents > 0 {
			return false, false, fmt.Errorf("%w: step %q returned ErrPending, which only a gate that nothing waits for may do", ErrStepFailed, l.id)
		}
		return false, true, nil
	case r.err != nil:
		return false, false, &stepError{id: l.id, err: r.err}
	}
	if err := checkOutputs(&l.target, r.out); err != nil {
		return false, false, fmt.Errorf("%w: step %q: %v", ErrInvalidOutput, l.id, err)
	}
	if gate && r.out["passed"] != "true" {
		return false, false, fmt.Errorf("%w: step %q", ErrGateFailed, l.id)
	}
	return false, false, nil
}
