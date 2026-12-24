package workflow

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

var pair = map[string]string{"core": "https://github.com/o/core/pull/1", "terminal": "https://github.com/o/terminal/pull/2"}

func TestRunReview(t *testing.T) {
	plan := compile(t, examples(t), "github/review", map[string]string{"pr": "https://github.com/o/r/pull/1"})
	var f fake
	out, err := plan.Run(t.Context(), f.invoke)
	if err != nil {
		t.Fatal(err)
	}
	want := []call{
		{"fetch", "github/read-pr", map[string]string{"url": "https://github.com/o/r/pull/1"}},
		{"inspect", "github/reviewer", map[string]string{"change": "fetch:change"}},
	}
	if !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("calls %+v, want %+v", f.calls, want)
	}
	if !reflect.DeepEqual(out, map[string]string{"findings": "inspect:findings"}) {
		t.Fatalf("outputs %v", out)
	}
}

func TestRunNestedRepeatedWorkflowsWithGates(t *testing.T) {
	plan := compile(t, pairAction(t), "tracks-engineering/verify-pair", pair)
	var f fake
	out, err := plan.Run(t.Context(), f.invoke)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, f.ids(), stepIDs(plan))
	byID := map[string]map[string]string{}
	for _, c := range f.calls {
		byID[c.id] = c.inputs
	}
	for id, want := range map[string]map[string]string{
		"core-review/fetch":       {"url": pair["core"]},
		"core-review/inspect":     {"change": "core-review/fetch:change"},
		"terminal-review/fetch":   {"url": pair["terminal"]},
		"terminal-review/inspect": {"change": "terminal-review/fetch:change"},
		"check-core":              {"report": "core-review/inspect:findings"},
		"check-terminal":          {"report": "terminal-review/inspect:findings"},
	} {
		if !reflect.DeepEqual(byID[id], want) {
			t.Errorf("%s got %v, want %v", id, byID[id], want)
		}
	}
	if !reflect.DeepEqual(out, map[string]string{"core-passed": "true", "terminal-passed": "true"}) {
		t.Fatalf("outputs %v", out)
	}
}

func TestFalseGateStopsTheRun(t *testing.T) {
	plan := compile(t, pairAction(t), "tracks-engineering/verify-pair", pair)
	f := fake{reply: func(s Step, _ map[string]string) (map[string]string, error) {
		if s.ID == "check-core" {
			return map[string]string{"passed": "false"}, nil
		}
		return nil, nil
	}}
	out, err := plan.Run(t.Context(), f.invoke)
	if !errors.Is(err, ErrGateFailed) || out != nil {
		t.Fatalf("got %v, %v", out, err)
	}
	wantError(t, err, `"check-core"`)
	equal(t, f.ids(), stepIDs(plan)[:5])
}

func TestInvocationFailure(t *testing.T) {
	plan := compile(t, pairAction(t), "tracks-engineering/verify-pair", pair)
	cause := errors.New("boom " + secret)
	f := fake{reply: func(s Step, _ map[string]string) (map[string]string, error) {
		if s.ID == "terminal-review/fetch" {
			return nil, cause
		}
		return nil, nil
	}}
	out, err := plan.Run(t.Context(), f.invoke)
	if out != nil || !errors.Is(err, ErrStepFailed) || !errors.Is(err, cause) {
		t.Fatalf("got %v, %v", out, err)
	}
	wantError(t, err, `"terminal-review/fetch"`)
	equal(t, f.ids(), stepIDs(plan)[:3])
}

func TestInvalidOutputs(t *testing.T) {
	plan := compile(t, pairAction(t), "tracks-engineering/verify-pair", pair)
	for name, tc := range map[string]struct {
		step string
		out  map[string]string
		want string
	}{
		"missing":      {"core-review/fetch", map[string]string{}, `missing output "change"`},
		"undeclared":   {"core-review/fetch", map[string]string{"change": "c", "extra": "e"}, `undeclared output "extra"`},
		"wrong name":   {"core-review/fetch", map[string]string{"diff": secret}, "undeclared output"},
		"empty":        {"core-review/fetch", map[string]string{"change": " "}, `output "change" is empty`},
		"too long":     {"core-review/fetch", map[string]string{"change": strings.Repeat("a", maxOutputBytes+1)}, "exceeds"},
		"bad boolean":  {"check-core", map[string]string{"passed": secret}, `output "passed" expected true or false`},
		"truthy":       {"check-core", map[string]string{"passed": "True"}, "expected true or false"},
		"extra gate":   {"check-core", map[string]string{"passed": "true", "why": secret}, "undeclared"},
		"control char": {"core-review/inspect", map[string]string{"findings": "a\x00" + secret}, "control character"},
	} {
		t.Run(name, func(t *testing.T) {
			f := fake{reply: func(s Step, _ map[string]string) (map[string]string, error) {
				if s.ID == tc.step {
					return tc.out, nil
				}
				return nil, nil
			}}
			out, err := plan.Run(t.Context(), f.invoke)
			if out != nil || !errors.Is(err, ErrInvalidOutput) {
				t.Fatalf("got %v, %v", out, err)
			}
			wantError(t, err, tc.want, `"`+tc.step+`"`)
			if got := f.ids(); got[len(got)-1] != tc.step {
				t.Fatalf("ran past the invalid step: %v", got)
			}
		})
	}
}

func TestCancellation(t *testing.T) {
	plan := compile(t, pairAction(t), "tracks-engineering/verify-pair", pair)

	t.Run("before", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		var f fake
		out, err := plan.Run(ctx, f.invoke)
		if out != nil || !errors.Is(err, context.Canceled) || len(f.calls) != 0 {
			t.Fatalf("got %v, %v after %v", out, err, f.ids())
		}
	})
	t.Run("during a step that succeeds", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		f := fake{reply: func(s Step, _ map[string]string) (map[string]string, error) {
			if s.ID == "core-review/inspect" {
				cancel()
			}
			return nil, nil
		}}
		out, err := plan.Run(ctx, f.invoke)
		if out != nil || !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v, %v", out, err)
		}
		equal(t, f.ids(), stepIDs(plan)[:2])
	})
	t.Run("during a step that fails", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		f := fake{reply: func(s Step, _ map[string]string) (map[string]string, error) {
			cancel()
			return nil, errors.New("killed")
		}}
		_, err := plan.Run(ctx, f.invoke)
		if !errors.Is(err, context.Canceled) || errors.Is(err, ErrStepFailed) {
			t.Fatalf("a cancelled run isn't a step failure: %v", err)
		}
		equal(t, f.ids(), stepIDs(plan)[:1])
	})
	t.Run("deadline", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 0)
		defer cancel()
		var f fake
		if _, err := plan.Run(ctx, f.invoke); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("got %v", err)
		}
	})
}

func TestRunIsIsolatedAndRepeatable(t *testing.T) {
	plugins := examples(t)
	plan := compile(t, plugins, "github/review", map[string]string{"pr": "https://github.com/o/r/pull/1"})
	snapshot := plan.Steps[0].Target

	plugins[0].Contributions[0].Outputs["change"] = protocolOutput("number")
	plugins[0].Contributions[0].Inputs["url"] = protocolInput("number")
	plugins[0].Contributions[0].ID = "mutated"
	if plan.Steps[0].Target.ID != "github/read-pr" || !reflect.DeepEqual(plan.Steps[0].Target, snapshot) {
		t.Fatalf("plan aliases the catalogue: %+v", plan.Steps[0].Target)
	}

	f := fake{reply: func(s Step, in map[string]string) (map[string]string, error) {
		out := defaults(s)
		clear(s.Target.Outputs)
		in["url"] = "tampered"
		return out, nil
	}}
	first, err := plan.Run(t.Context(), f.invoke)
	if err != nil {
		t.Fatal(err)
	}
	var g fake
	second, err := plan.Run(t.Context(), g.invoke)
	if err != nil || !reflect.DeepEqual(first, second) {
		t.Fatalf("a rerun differs: %v %v", second, err)
	}
	if g.calls[0].inputs["url"] != "https://github.com/o/r/pull/1" || len(g.calls[0].inputs) != 1 {
		t.Fatalf("a step's inputs leaked between runs: %v", g.calls[0].inputs)
	}
}

func TestRunRefusesPlansNotFromCompile(t *testing.T) {
	good := compile(t, examples(t), "github/review", map[string]string{"pr": "https://github.com/o/r/pull/1"})
	swapped := good
	swapped.Steps = []Step{good.Steps[1], good.Steps[0]}
	truncated := good
	truncated.Steps = good.Steps[:1]
	for name, plan := range map[string]Plan{"zero": {}, "swapped": swapped, "truncated": truncated, "steps only": {Steps: good.Steps}} {
		t.Run(name, func(t *testing.T) {
			var f fake
			if out, err := plan.Run(t.Context(), f.invoke); err == nil || out != nil || len(f.calls) != 0 {
				t.Fatalf("ran %v: %v, %v", f.ids(), out, err)
			}
		})
	}
	if _, err := good.Run(t.Context(), nil); err == nil {
		t.Fatal("accepted a nil invoke")
	}
}

func TestCallbackSeesOutputsOnlyOnce(t *testing.T) {
	plan := compile(t, resolved(t, map[string]string{"ordering": ordering}), "ordering/go", nil)
	var f fake
	out, err := plan.Run(t.Context(), f.invoke)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, f.ids(), []string{"solo", "first", "second", "report"})
	if f.calls[3].inputs["after"] != "second:out" || len(f.calls[0].inputs) != 0 {
		t.Fatalf("wrong inputs: %+v", f.calls)
	}
	if !reflect.DeepEqual(out, map[string]string{"report": "report:out"}) {
		t.Fatalf("only the declared outputs are returned: %v", out)
	}
}
