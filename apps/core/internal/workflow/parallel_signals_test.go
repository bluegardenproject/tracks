package workflow

import (
	"context"
	"errors"
	"testing"
)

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
