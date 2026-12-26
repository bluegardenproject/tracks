package core

import (
	"context"
	"crypto/rand"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/bluegardenproject/tracks/apps/core/internal/bindings"
	"github.com/bluegardenproject/tracks/apps/core/internal/plugin"
	"github.com/bluegardenproject/tracks/apps/core/internal/prreview"
	"github.com/bluegardenproject/tracks/packages/protocol"
)

type activeRun struct {
	grant  string
	cancel context.CancelCauseFunc
}

var errInterrupted = errors.New("Core stopped")

func (c *service) stopRuns() {
	c.pluginsMu.Lock()
	for _, r := range c.running {
		r.cancel(errInterrupted)
	}
	c.pluginsMu.Unlock()
	c.workers.Wait()
}

func (c *service) cancelGrant(grant string) {
	for _, r := range c.running {
		if r.grant == grant {
			r.cancel(context.Canceled)
		}
	}
}

func (c *service) workflows(req protocol.Request) (protocol.Reply, error) {
	var reply protocol.Reply
	switch req.Op {
	case "get_run":
		run, err := c.db.Run(req.ID)
		return protocol.Reply{Run: run}, err
	case "forget_run":
		return reply, c.db.ForgetRun(req.ID)
	}

	c.pluginsMu.Lock()
	defer c.pluginsMu.Unlock()
	if req.Op == "decide_run" {
		return reply, c.decideRun(req)
	}
	if req.Op == "cancel_run" {
		r, ok := c.running[req.ID]
		if !ok {
			return reply, c.decideRun(req)
		}
		r.cancel(context.Canceled)
		return reply, nil
	}
	if req.StationID == "" {
		return reply, errors.New("select a Station for this workflow")
	}
	if req.Op == "revoke_workflow" {
		if err := c.db.Revoke(req.StationID, req.Name, req.Grant); err != nil {
			return reply, err
		}
		c.cancelGrant(req.Grant)
		return reply, nil
	}
	st, err := c.station(req.StationID)
	if err != nil {
		return reply, err
	}
	name, _, _ := strings.Cut(req.Name, "/")
	if !slices.Contains(st.Plugins, name) {
		return reply, errors.New("enable this plugin in the selected Station first")
	}
	sources, err := c.db.PluginSources()
	if err != nil {
		return reply, err
	}
	items, err := plugin.Snapshots(sources, "")
	if err != nil {
		return reply, err
	}
	var catalogue []protocol.Plugin
	var owner protocol.Plugin
	for _, p := range items {
		if !slices.Contains(st.Plugins, p.Name) {
			continue
		}
		catalogue = append(catalogue, p.Plugin)
		if p.Name == name && p.Digest == req.Digest {
			owner = p.Plugin
		}
	}
	var action protocol.WorkflowAction
	for _, a := range bindings.Inspect(catalogue, owner) {
		if a.ID == req.Name {
			action = a
			break
		}
	}
	if action.ID == "" {
		return reply, errors.New("workflow unsupported or changed; inspect the plugin again")
	}
	if action.Problem != "" {
		return reply, errors.New(action.Problem)
	}
	if st.Agent.Engine != action.Engine {
		return reply, errors.New("this review requires a Claude Station engine")
	}
	if req.Op == "grant_workflow" {
		if err := prreview.ValidateCredential(req.CredentialRef); err != nil {
			return reply, err
		}
		action.Grant, action.Provider = rand.Text(), "gh"
		if req.CredentialRef != "" {
			action.Provider = "1Password"
		}
		return reply, c.db.Grant(st.ID, name, action, req.CredentialRef)
	}
	if req.Op != "start_workflow" {
		return reply, errors.New("unknown workflow operation")
	}
	return c.startWorkflow(req, st, action, catalogue)
}

func (c *service) startWorkflow(req protocol.Request, st protocol.Station, action protocol.WorkflowAction, catalogue []protocol.Plugin) (protocol.Reply, error) {
	var reply protocol.Reply
	if req.CredentialRef != "" || req.Engine != "" || req.Model != "" {
		return reply, errors.New("configure credentials and agent in Station Settings before launching")
	}
	if !slices.ContainsFunc(st.Actions, func(a protocol.WorkflowAction) bool {
		return a.ID == action.ID && a.Digest == action.Digest && a.Grant == req.Grant
	}) {
		return reply, errors.New("workflow approval missing or changed")
	}
	if len(c.running) >= 4 {
		return reply, errors.New("four workflows are already running")
	}
	program, err := bindings.Compile(catalogue, req.Name, req.Inputs)
	if err != nil {
		return reply, err
	}
	subjects, err := program.Subjects(req.Inputs)
	if err != nil {
		return reply, err
	}
	run := protocol.Run{
		ID: rand.Text()[:idSize], StationID: st.ID, Workflow: action.ID, Digest: action.Digest,
		Agent: st.Agent, Title: action.Title, State: "running", Started: time.Now().Unix(),
	}
	var urls []string
	for _, step := range program.Plan.Steps {
		op := program.Operations[step.ID]
		run.Steps = append(run.Steps, step.Target.Title)
		run.Progress = append(run.Progress, protocol.RunStep{
			ID: step.ID, Uses: step.Target.ID, Needs: step.Needs, Source: op.Source,
			Subject: subjects[step.ID], State: "pending", Outputs: op.Outputs,
		})
		if url := subjects[step.ID]; url != "" {
			urls = append(urls, url)
		}
	}
	run.Subject = strings.Join(urls, " · ")
	if err := c.db.CreateRun(run, req.Grant); err != nil {
		return reply, err
	}
	if c.running == nil {
		c.running = make(map[string]activeRun)
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	c.running[run.ID] = activeRun{req.Grant, cancel}
	exec := execution{service: c, run: run, grant: req.Grant, program: program, inputs: maps.Clone(req.Inputs)}
	exec.run.Progress = slices.Clone(run.Progress)
	exec.run.Evidence = map[string]string{}
	c.workers.Go(func() {
		defer cancel(nil)
		exec.execute(ctx)
	})
	return protocol.Reply{Run: &run}, nil
}

// Decisions apply to one immutable piece of evidence, never a moving PR
// or an entire Station. pluginsMu serializes answers with revocation.
func (c *service) decideRun(req protocol.Request) error {
	run, err := c.db.Run(req.ID)
	if err != nil {
		return err
	}
	if run.State != "waiting" {
		return errors.New("run is not waiting for a decision")
	}
	if req.Op == "cancel_run" {
		run.State = "cancelled"
		return c.finishDecision(run)
	}
	i := slices.IndexFunc(run.Progress, func(s protocol.RunStep) bool { return s.ID == req.Step && s.State == "waiting" })
	if i < 0 || req.Revision == "" || run.Progress[i].Revision != req.Revision {
		return errors.New("decision is missing, stale or already answered")
	}
	step := &run.Progress[i]
	if run.Evidence[step.Source] == "" {
		return errors.New("review evidence is unavailable")
	}
	switch req.Decision {
	case "approve":
		step.State = "approved"
	case "reject":
		step.State = "rejected"
		run.State = "rejected"
	default:
		return errors.New("choose approve or reject")
	}
	return c.finishDecision(run)
}

func (c *service) finishDecision(run *protocol.Run) error {
	remaining := false
	for i := range run.Progress {
		s := &run.Progress[i]
		if s.State == "waiting" {
			if run.State != "waiting" {
				s.State = "cancelled"
			} else {
				remaining = true
			}
		}
		if n := len(s.Attempts); n > 0 && s.Attempts[n-1].State == "waiting" && s.State != "waiting" {
			s.Attempts[n-1].State = s.State
			s.Attempts[n-1].Ended = time.Now().UnixMilli()
		}
	}
	if !remaining && run.State == "waiting" {
		run.State = "completed"
	}
	return c.db.UpdateRun(*run, "waiting")
}
