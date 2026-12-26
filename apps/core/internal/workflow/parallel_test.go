package workflow

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
)

func TestNeedsAndSources(t *testing.T) {
	plan := schedPlan(t, "sched/fan")
	byID := map[string]Step{}
	for _, s := range plan.Steps {
		byID[s.ID] = s
	}
	for id, want := range map[string]struct {
		needs   []string
		sources map[string]string
	}{
		"vet/produce": {nil, map[string]string{"a": "inputs.seed"}},
		"vet/check":   {[]string{"vet/produce"}, map[string]string{"report": "vet/produce.out"}},
		"a/left":      {nil, map[string]string{"a": "inputs.seed"}},
		"a/join":      {[]string{"a/left", "a/right"}, map[string]string{"a": "a/left.out", "b": "a/right.out"}},
		// reading the output of vet waits for the whole workflow, its gate included
		"after": {[]string{"vet/produce", "vet/check"}, map[string]string{"a": "vet/produce.out", "mode": "inputs.mode"}},
		// both pairs finish before merge starts, not only their joins
		"merge": {[]string{"a/left", "a/right", "a/join", "b/left", "b/right", "b/join"}, map[string]string{"a": "a/join.out", "b": "b/join.out"}},
		"note":  {nil, nil},
	} {
		got := byID[id]
		if !slices.Equal(got.Needs, want.needs) || !reflect.DeepEqual(got.Sources, want.sources) {
			t.Errorf("%s: needs %v sources %v, want %v %v", id, got.Needs, got.Sources, want.needs, want.sources)
		}
	}
	want := map[string]string{"result": "merge.out", "vetted": "after.out"}
	if got := plan.OutputSources(); !reflect.DeepEqual(got, want) {
		t.Errorf("output sources %v, want %v", got, want)
	}
}

func TestExplicitNeedsAndWorkflowBoundaries(t *testing.T) {
	const text = `schema: tracks/plugin@2
name: bound
version: 1.0.0
contributions:
  - name: unit
    kind: step
    title: Unit
    description: One unit of work
    permissions: []
    outputs:
      out: {type: text, description: Result}
  - name: inner
    kind: workflow
    title: Inner
    description: Two independent units
    steps:
      - id: x
        uses: bound/unit
      - id: y
        uses: bound/unit
  - name: go
    kind: workflow
    exposure: action
    title: Go
    description: Explicit needs around a workflow call
    steps:
      - id: first
        uses: bound/unit
      - id: mid
        uses: bound/inner
        needs: [first]
      - id: last
        uses: bound/unit
        needs: [mid]
`
	plan := compile(t, resolved(t, map[string]string{"bound": text}), "bound/go", nil)
	got := map[string][]string{}
	for _, s := range plan.Steps {
		got[s.ID] = s.Needs
	}
	want := map[string][]string{
		"first": nil, "mid/x": {"first"}, "mid/y": {"first"}, "last": {"mid/x", "mid/y"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("needs %v, want %v", got, want)
	}
}

func TestStepsAreIsolated(t *testing.T) {
	plan := schedPlan(t, "sched/fan")
	plan.Steps[len(plan.Steps)-1].Needs = []string{"zzz"}
	plan.Steps[0].Sources["a"] = "tampered"
	want := schedPlan(t, "sched/fan")
	var r recorder
	r.reply = func(_ context.Context, s Step, in map[string]string) (map[string]string, error) {
		out := defaults(s)
		clear(s.Sources)
		for i := range s.Needs {
			s.Needs[i] = "tampered"
		}
		clear(s.Target.Outputs)
		return out, nil
	}
	first, err := plan.RunParallel(t.Context(), 4, r.invoke)
	if err != nil {
		t.Fatal(err)
	}
	var r2 recorder
	second, err := want.RunParallel(t.Context(), 4, r2.invoke)
	if err != nil || !reflect.DeepEqual(first, second) {
		t.Fatalf("tampering leaked: %v, %v", second, err)
	}
	for _, s := range want.Steps {
		if s.Needs != nil && s.Needs[0] == "tampered" {
			t.Fatal("callback mutation reached the plan")
		}
	}
	out := want.OutputSources()
	out["result"] = "tampered"
	if want.OutputSources()["result"] != "merge.out" {
		t.Fatal("OutputSources aliases the plan")
	}
	if got := (Plan{}).OutputSources(); len(got) != 0 {
		t.Fatalf("zero plan has output sources: %v", got)
	}
}

func TestSerialMatchesPlanOrder(t *testing.T) {
	for _, action := range []string{"sched/fan", "sched/gated"} {
		plan := schedPlan(t, action)
		var serial, one recorder
		a, err := plan.Run(t.Context(), serial.invoke)
		if err != nil {
			t.Fatal(err)
		}
		b, err := plan.RunParallel(t.Context(), 1, one.invoke)
		if err != nil || !reflect.DeepEqual(a, b) {
			t.Fatalf("%s: %v, %v", action, b, err)
		}
		equal(t, serial.started(), stepIDs(plan))
		equal(t, one.started(), stepIDs(plan))
	}
}

func TestIndependentLeavesOverlap(t *testing.T) {
	plan := schedPlan(t, "sched/fan")
	// vet/produce, a/left, a/right, b/left, b/right and note have no prerequisites.
	gate := newBarrier(t, 6)
	var r recorder
	r.reply = func(_ context.Context, s Step, _ map[string]string) (map[string]string, error) {
		if len(s.Needs) == 0 {
			gate.wait()
		}
		return nil, nil
	}
	if _, err := plan.RunParallel(t.Context(), 6, r.invoke); err != nil {
		t.Fatal(err)
	}
}

func TestPrerequisitesAreRespected(t *testing.T) {
	plan := schedPlan(t, "sched/fan")
	var r recorder
	if _, err := plan.RunParallel(t.Context(), 8, r.invoke); err != nil {
		t.Fatal(err)
	}
	for _, s := range plan.Steps {
		for _, need := range s.Needs {
			if r.at("end "+need) > r.at("start "+s.ID) || r.at("end "+need) < 0 {
				t.Errorf("%s started before %s ended: %v", s.ID, need, r.events)
			}
		}
	}
	equal(t, slices.Sorted(slices.Values(r.started())), slices.Sorted(slices.Values(stepIDs(plan))))
}

func TestConcurrencyIsBounded(t *testing.T) {
	plan := schedPlan(t, "sched/fan")
	const limit = 2
	var cur, peak, calls atomic.Int32
	arrived := make(chan struct{}, limit)
	release := make(chan struct{})
	var r recorder
	r.reply = func(_ context.Context, _ Step, _ map[string]string) (map[string]string, error) {
		n := cur.Add(1)
		defer cur.Add(-1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		if calls.Add(1) <= limit {
			arrived <- struct{}{}
			<-release
		}
		return nil, nil
	}
	done := make(chan error, 1)
	go func() { _, err := plan.RunParallel(t.Context(), limit, r.invoke); done <- err }()
	for range limit {
		<-arrived
	}
	close(release)
	if err := <-done; err != nil || peak.Load() != limit {
		t.Fatalf("err %v, peak %d", err, peak.Load())
	}
}

func TestFailureCancelsSiblingsAndDrains(t *testing.T) {
	plan := schedPlan(t, "sched/fan")
	cause := errors.New("boom " + secret)
	sibling := newBarrier(t, 2)
	var drained atomic.Bool
	var r recorder
	r.reply = func(ctx context.Context, s Step, _ map[string]string) (map[string]string, error) {
		switch s.ID {
		case "a/left":
			sibling.wait()
			return nil, cause
		case "b/left":
			sibling.wait()
			<-ctx.Done()
			drained.Store(true)
			return nil, ctx.Err()
		case "note", "vet/produce", "a/right", "b/right":
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return nil, nil
	}
	out, err := plan.RunParallel(t.Context(), 6, r.invoke)
	if out != nil || !errors.Is(err, ErrStepFailed) || !errors.Is(err, cause) || errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, %v", out, err)
	}
	wantError(t, err, `"a/left"`)
	if !drained.Load() {
		t.Fatal("returned before an in-flight sibling finished")
	}
	for _, id := range r.started() {
		if slices.Contains([]string{"a/join", "b/join", "merge", "after", "vet/check"}, id) {
			t.Errorf("started %s after the failure", id)
		}
	}
}

func TestFalseGateCancelsSiblings(t *testing.T) {
	plan := schedPlan(t, "sched/fan")
	both := newBarrier(t, 2)
	var drained atomic.Bool
	var r recorder
	r.reply = func(ctx context.Context, s Step, _ map[string]string) (map[string]string, error) {
		switch s.ID {
		case "vet/check":
			both.wait()
			return map[string]string{"passed": "false"}, nil
		case "note":
			both.wait()
			<-ctx.Done()
			drained.Store(true)
			return nil, ctx.Err()
		}
		return nil, nil
	}
	out, err := plan.RunParallel(t.Context(), 6, r.invoke)
	if out != nil || !errors.Is(err, ErrGateFailed) || errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, %v", out, err)
	}
	wantError(t, err, `"vet/check"`)
	if !drained.Load() {
		t.Fatal("returned before an in-flight sibling finished")
	}
	if r.at("start after") >= 0 {
		t.Error("started a step that waits for the failed gate")
	}
}

func TestCancellationDrains(t *testing.T) {
	plan := schedPlan(t, "sched/fan")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	both := newBarrier(t, 2)
	var returned atomic.Int32
	var r recorder
	r.reply = func(ctx context.Context, s Step, _ map[string]string) (map[string]string, error) {
		if s.ID != "a/left" && s.ID != "b/left" {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		both.wait()
		if s.ID == "a/left" {
			cancel()
		}
		<-ctx.Done()
		returned.Add(1)
		return nil, ctx.Err()
	}
	out, err := plan.RunParallel(ctx, 6, r.invoke)
	if out != nil || !errors.Is(err, context.Canceled) || errors.Is(err, ErrStepFailed) {
		t.Fatalf("got %v, %v", out, err)
	}
	if returned.Load() != 2 {
		t.Fatalf("returned before the in-flight steps did: %d", returned.Load())
	}
	if n := len(r.started()); n != 6 {
		t.Fatalf("started more work after cancelling: %v", r.started())
	}
}

func TestFirstRealErrorIsKept(t *testing.T) {
	plan := schedPlan(t, "sched/fan")
	first, second := errors.New("first"), errors.New("second")
	var r recorder
	r.reply = func(ctx context.Context, s Step, _ map[string]string) (map[string]string, error) {
		switch s.ID {
		case "a/left":
			return nil, first
		case "b/left":
			// a real failure of its own, but only after the first one cancelled the run
			<-ctx.Done()
			return nil, second
		}
		<-ctx.Done()
		return nil, ctx.Err()
	}
	_, err := plan.RunParallel(t.Context(), 6, r.invoke)
	if !errors.Is(err, ErrStepFailed) || !errors.Is(err, first) || errors.Is(err, second) {
		t.Fatalf("got %v", err)
	}
	wantError(t, err, `"a/left"`)
}

func TestSkip(t *testing.T) {
	plan := schedPlan(t, "sched/fan")
	skipping := func(id string) *recorder {
		return &recorder{reply: func(_ context.Context, s Step, _ map[string]string) (map[string]string, error) {
			if s.ID == id {
				return nil, ErrSkip
			}
			return nil, nil
		}}
	}
	t.Run("allowed", func(t *testing.T) {
		for _, run := range []func(*recorder) (map[string]string, error){
			func(r *recorder) (map[string]string, error) { return plan.Run(t.Context(), r.invoke) },
			func(r *recorder) (map[string]string, error) { return plan.RunParallel(t.Context(), 4, r.invoke) },
		} {
			r := skipping("note")
			out, err := run(r)
			if err != nil || out["result"] != "merge:out" || len(r.started()) != len(plan.Steps) {
				t.Fatalf("got %v, %v after %v", out, err, r.started())
			}
		}
	})
	for _, id := range []string{"vet/check", "vet/produce", "a/left", "a/join", "merge", "after"} {
		t.Run("refused "+id, func(t *testing.T) {
			r := skipping(id)
			out, err := plan.RunParallel(t.Context(), 4, r.invoke)
			if out != nil || !errors.Is(err, ErrStepFailed) {
				t.Fatalf("got %v, %v", out, err)
			}
			wantError(t, err, `"`+id+`"`, "ErrSkip")
		})
	}
	t.Run("wrapped", func(t *testing.T) {
		r := &recorder{reply: func(_ context.Context, s Step, _ map[string]string) (map[string]string, error) {
			if s.ID == "note" {
				return nil, errors.Join(errors.New("optional"), ErrSkip)
			}
			return nil, nil
		}}
		if _, err := plan.RunParallel(t.Context(), 4, r.invoke); err != nil {
			t.Fatal(err)
		}
	})
}

func TestPendingGate(t *testing.T) {
	plan := schedPlan(t, "sched/gated")
	pending := func(id string) *recorder {
		return &recorder{reply: func(_ context.Context, s Step, _ map[string]string) (map[string]string, error) {
			if s.ID == id {
				return nil, ErrPending
			}
			return nil, nil
		}}
	}
	t.Run("other work continues", func(t *testing.T) {
		r := pending("check")
		out, err := plan.RunParallel(t.Context(), 1, r.invoke)
		if out != nil || err != ErrPending {
			t.Fatalf("got %v, %v", out, err)
		}
		equal(t, r.started(), []string{"produce", "check", "side"})
	})
	t.Run("serial", func(t *testing.T) {
		r := pending("check")
		if out, err := plan.Run(t.Context(), r.invoke); out != nil || !errors.Is(err, ErrPending) {
			t.Fatalf("got %v, %v", out, err)
		}
	})
	t.Run("a failure wins", func(t *testing.T) {
		r := &recorder{reply: func(_ context.Context, s Step, _ map[string]string) (map[string]string, error) {
			switch s.ID {
			case "check":
				return nil, ErrPending
			case "side":
				return nil, errors.New("boom")
			}
			return nil, nil
		}}
		if _, err := plan.RunParallel(t.Context(), 1, r.invoke); !errors.Is(err, ErrStepFailed) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("not for a step", func(t *testing.T) {
		out, err := plan.RunParallel(t.Context(), 2, pending("side").invoke)
		if out != nil || !errors.Is(err, ErrStepFailed) {
			t.Fatalf("got %v, %v", out, err)
		}
		wantError(t, err, `"side"`, "ErrPending")
	})
	t.Run("not with a step waiting", func(t *testing.T) {
		out, err := schedPlan(t, "sched/fan").RunParallel(t.Context(), 2, pending("vet/check").invoke)
		if out != nil || !errors.Is(err, ErrStepFailed) {
			t.Fatalf("got %v, %v", out, err)
		}
		wantError(t, err, `"vet/check"`)
	})
	t.Run("skipping a gate", func(t *testing.T) {
		r := &recorder{reply: func(_ context.Context, s Step, _ map[string]string) (map[string]string, error) {
			if s.ID == "check" {
				return nil, ErrSkip
			}
			return nil, nil
		}}
		if _, err := plan.RunParallel(t.Context(), 2, r.invoke); !errors.Is(err, ErrStepFailed) {
			t.Fatalf("got %v", err)
		}
	})
}

func TestPanicIsRaisedAfterDraining(t *testing.T) {
	plan := schedPlan(t, "sched/fan")
	var drained atomic.Bool
	var r recorder
	r.reply = func(ctx context.Context, s Step, _ map[string]string) (map[string]string, error) {
		switch s.ID {
		case "a/left":
			panic("kaboom")
		case "note":
			<-ctx.Done()
			drained.Store(true)
			return nil, ctx.Err()
		}
		<-ctx.Done()
		return nil, ctx.Err()
	}
	defer func() {
		if v := recover(); v != "kaboom" || !drained.Load() {
			t.Fatalf("recovered %v, drained %v", v, drained.Load())
		}
	}()
	plan.RunParallel(t.Context(), 6, r.invoke)
	t.Fatal("no panic")
}

func TestRunParallelRefusals(t *testing.T) {
	plan := schedPlan(t, "sched/gated")
	var r recorder
	for _, limit := range []int{0, -1} {
		if out, err := plan.RunParallel(t.Context(), limit, r.invoke); err == nil || out != nil {
			t.Fatalf("limit %d: %v, %v", limit, out, err)
		}
	}
	if _, err := plan.RunParallel(t.Context(), 2, nil); err == nil {
		t.Fatal("accepted a nil invoke")
	}
	if _, err := (Plan{}).RunParallel(t.Context(), 2, r.invoke); err == nil {
		t.Fatal("ran a zero plan")
	}
	if len(r.events) != 0 {
		t.Fatalf("ran %v", r.events)
	}
}

func TestRepeatedAndConcurrentRuns(t *testing.T) {
	plan := schedPlan(t, "sched/fan")
	var wg sync.WaitGroup
	results := make([]map[string]string, 8)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var r recorder
			out, err := plan.RunParallel(t.Context(), 1+i%4, r.invoke)
			if err != nil {
				t.Error(err)
			}
			results[i] = out
		}()
	}
	wg.Wait()
	for _, out := range results {
		if !reflect.DeepEqual(out, results[0]) {
			t.Fatalf("runs differ: %v vs %v", out, results[0])
		}
	}
}
