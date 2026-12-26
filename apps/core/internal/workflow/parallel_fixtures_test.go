package workflow

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const sched = `schema: tracks/plugin@2
name: sched
version: 1.0.0
contributions:
  - name: unit
    kind: step
    title: Unit
    description: One unit of work
    permissions: []
    inputs:
      a: {type: text, optional: true, description: First}
      b: {type: text, optional: true, description: Second}
      mode: {type: choice, choices: [fast, slow], default: fast, description: Speed}
    outputs:
      out: {type: text, description: Result}
  - name: check
    kind: gate
    title: Check
    description: Gate on a report
    permissions: []
    inputs:
      report: {type: text, description: Report}
    outputs:
      passed: {type: boolean, description: Passed}
  - name: pair
    kind: workflow
    title: Pair
    description: Two independent units joined
    inputs:
      seed: {type: text, description: Seed}
    steps:
      - id: left
        uses: sched/unit
        with: {a: inputs.seed}
      - id: right
        uses: sched/unit
        with: {a: inputs.seed}
      - id: join
        uses: sched/unit
        with: {a: left.out, b: right.out}
    outputs:
      out: {type: text, description: Joined, from: join.out}
  - name: vetted
    kind: workflow
    title: Vetted
    description: A unit and a gate on it
    inputs:
      seed: {type: text, description: Seed}
    steps:
      - id: produce
        uses: sched/unit
        with: {a: inputs.seed}
      - id: check
        uses: sched/check
        with: {report: produce.out}
    outputs:
      out: {type: text, description: Produced, from: produce.out}
  - name: fan
    kind: workflow
    exposure: action
    title: Fan
    description: Fans out and in
    inputs:
      seed: {type: text, description: Seed}
      mode: {type: choice, choices: [fast, slow], default: slow, description: Speed}
    steps:
      - id: vet
        uses: sched/vetted
        with: {seed: inputs.seed}
      - id: a
        uses: sched/pair
        with: {seed: inputs.seed}
      - id: b
        uses: sched/pair
        with: {seed: inputs.seed}
      - id: after
        uses: sched/unit
        with: {a: vet.out, mode: inputs.mode}
      - id: merge
        uses: sched/unit
        with: {a: a.out, b: b.out}
      - id: note
        uses: sched/unit
    outputs:
      result: {type: text, description: Merged, from: merge.out}
      vetted: {type: text, description: After the gate, from: after.out}
  - name: gated
    kind: workflow
    exposure: action
    title: Gated
    description: A gate nothing waits for
    steps:
      - id: produce
        uses: sched/unit
      - id: check
        uses: sched/check
        with: {report: produce.out}
      - id: side
        uses: sched/unit
    outputs:
      out: {type: text, description: Produced, from: produce.out}
`

func schedPlan(t *testing.T, action string) Plan {
	t.Helper()
	inputs := map[string]string{"seed": "s"}
	if action == "sched/gated" {
		inputs = nil
	}
	return compile(t, resolved(t, map[string]string{"sched": sched}), action, inputs)
}

// recorder is a thread-safe fake that logs when each step starts and ends.
type recorder struct {
	mu     sync.Mutex
	events []string // "start id" and "end id"
	reply  func(context.Context, Step, map[string]string) (map[string]string, error)
}

func (r *recorder) log(e string) {
	r.mu.Lock()
	r.events = append(r.events, e)
	r.mu.Unlock()
}

func (r *recorder) invoke(ctx context.Context, s Step, in map[string]string) (map[string]string, error) {
	r.log("start " + s.ID)
	defer r.log("end " + s.ID)
	if r.reply != nil {
		if out, err := r.reply(ctx, s, in); out != nil || err != nil {
			return out, err
		}
	}
	return defaults(s), nil
}

func (r *recorder) started() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var ids []string
	for _, e := range r.events {
		if id, ok := strings.CutPrefix(e, "start "); ok {
			ids = append(ids, id)
		}
	}
	return ids
}

// position of an event in the log, or -1.
func (r *recorder) at(event string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Index(r.events, event)
}

// barrier releases everyone once n callers have arrived, or fails the test.
type barrier struct {
	t       *testing.T
	n       int
	mu      sync.Mutex
	arrived int
	open    chan struct{}
}

func newBarrier(t *testing.T, n int) *barrier {
	return &barrier{t: t, n: n, open: make(chan struct{})}
}

func (b *barrier) wait() {
	b.mu.Lock()
	b.arrived++
	if b.arrived == b.n {
		close(b.open)
	}
	b.mu.Unlock()
	select {
	case <-b.open:
	case <-time.After(10 * time.Second):
		b.t.Error("barrier timed out: steps did not overlap")
	}
}
