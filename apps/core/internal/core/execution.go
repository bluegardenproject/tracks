package core

import (
	"context"
	"errors"
	"log"
	"slices"
	"sync"
	"time"

	"github.com/bluegardenproject/tracks/apps/core/internal/bindings"
	"github.com/bluegardenproject/tracks/apps/core/internal/prreview"
	"github.com/bluegardenproject/tracks/apps/core/internal/workflow"
	"github.com/bluegardenproject/tracks/internal/termtext"
	"github.com/bluegardenproject/tracks/packages/protocol"
)

// The scheduler owns dependency ordering. A run serializes its checkpoints,
// not its provider calls. Only review evidence may leave the execution graph.
type execution struct {
	service *service
	program bindings.Program
	grant   string
	inputs  map[string]string
	mu      sync.Mutex
	run     protocol.Run
}

func (e *execution) step(id string) *protocol.RunStep {
	i := slices.IndexFunc(e.run.Progress, func(s protocol.RunStep) bool { return s.ID == id })
	if i < 0 {
		return nil
	}
	return &e.run.Progress[i]
}

func (e *execution) start(id string, op bindings.Operation) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	step := e.step(id)
	if len(step.Attempts) == 0 {
		e.run.Current++
	}
	if op.Skip(e.inputs) {
		step.State = "skipped"
		if err := e.service.db.UpdateRun(e.run, "running"); err != nil {
			return err
		}
		return workflow.ErrSkip
	}
	if source := e.step(op.Source); source != nil {
		step.Subject, step.Revision = source.Subject, source.Revision
	}
	step.State = "running"
	step.Attempts = append(step.Attempts, protocol.Attempt{Started: time.Now().UnixMilli(), State: "running"})
	return e.service.db.UpdateRun(e.run, "running")
}

func (e *execution) record(id, rev, evidence string, err error, retry bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := e.step(id)
	a := &s.Attempts[len(s.Attempts)-1]
	a.Ended = time.Now().UnixMilli()
	switch {
	case errors.Is(err, workflow.ErrPending):
		s.State = "waiting"
		a.Ended = 0
	case errors.Is(err, context.Canceled):
		s.State = "cancelled"
	case err != nil:
		s.State = "failed"
		a.Error = termtext.SingleLine(err.Error())
	default:
		s.State = "done"
		if rev != "" {
			s.Revision = rev
		}
		if evidence != "" {
			e.run.Evidence[id] = evidence
		}
	}
	a.State = s.State
	if retry {
		s.State = "retrying"
	}
	return e.service.db.UpdateRun(e.run, "running")
}

func (e *execution) invoke(ctx context.Context, step workflow.Step, in map[string]string) (map[string]string, error) {
	op := e.program.Operations[step.ID]
	for attempt := 0; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		ref, err := e.service.db.CredentialRef(e.run.StationID, e.run.Workflow, e.grant)
		if err != nil {
			return nil, err
		}
		if err := e.start(step.ID, op); err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		out, rev, err := op.Invoke(ctx, e.run.Agent, in, ref)
		evidence := termtext.Multiline(op.Evidence(out))
		if err == nil && op.Evidence(out) != "" && evidence == "" {
			err = errors.New("review did not contain readable evidence")
		}
		retry := attempt < op.Retries && op.IsRead() && errors.Is(err, prreview.ErrTransient)
		if saveErr := e.record(step.ID, rev, evidence, err, retry); saveErr != nil {
			return nil, saveErr
		}
		if !retry {
			return out, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Duration(attempt+1) * time.Second):
		}
	}
}

func (e *execution) execute(ctx context.Context) {
	_, err := e.program.Plan.RunParallel(ctx, 2, e.invoke)
	c := e.service
	c.pluginsMu.Lock()
	defer c.pluginsMu.Unlock()
	r := &e.run
	delete(c.running, r.ID)
	switch {
	case errors.Is(context.Cause(ctx), errInterrupted):
		r.State = "interrupted"
	case ctx.Err() != nil:
		r.State = "cancelled"
	case errors.Is(err, workflow.ErrPending):
		r.State = "waiting"
	case err != nil:
		r.State, r.Report = "failed", termtext.SingleLine(err.Error())
	default:
		r.State = "completed"
	}
	for i := range r.Progress {
		s := &r.Progress[i]
		if s.State == "failed" && len(s.Attempts) > 0 && r.State == "failed" {
			r.Report += ": " + s.Attempts[len(s.Attempts)-1].Error
		}
		if s.State == "pending" || s.State == "retrying" || s.State == "running" || s.State == "waiting" && r.State != "waiting" {
			s.State = "cancelled"
			if r.State == "interrupted" {
				s.State = "interrupted"
			}
			if n := len(s.Attempts); n > 0 && (s.Attempts[n-1].State == "running" || s.Attempts[n-1].State == "waiting") {
				s.Attempts[n-1].State = s.State
				s.Attempts[n-1].Ended = time.Now().UnixMilli()
			}
		}
	}
	// Single-review clients expect the original top-level revision and report.
	if len(r.Progress) == 2 && r.Progress[0].Revision != "" {
		r.Revision = r.Progress[0].Revision
		if r.State == "completed" {
			r.Report = r.Evidence[r.Progress[1].ID]
		}
	}
	if err := c.db.UpdateRun(*r, "running"); err != nil {
		log.Printf("cannot persist workflow completion %s: %v", r.ID, err)
	}
}
