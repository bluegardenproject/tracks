package core

import (
	"context"
	"crypto/rand"
	"errors"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/bluegardenproject/tracks/apps/core/internal/plugin"
	"github.com/bluegardenproject/tracks/apps/core/internal/prreview"
	"github.com/bluegardenproject/tracks/apps/core/internal/workflow"
	"github.com/bluegardenproject/tracks/internal/termtext"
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
	if req.Op == "cancel_run" {
		r, ok := c.running[req.ID]
		if !ok {
			return reply, errors.New("run is no longer active")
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
	var action protocol.WorkflowAction
	for _, p := range items {
		if !slices.Contains(st.Plugins, p.Name) {
			continue
		}
		catalogue = append(catalogue, p.Plugin)
		if p.Name == name && p.Digest == req.Digest {
			for _, a := range supportedActions(p.Plugin) {
				if a.ID == req.Name {
					action = a
				}
			}
		}
	}
	if action.ID == "" {
		return reply, errors.New("workflow unsupported or changed; inspect the plugin again")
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
	subject := req.Inputs[action.Input]
	if err := prreview.ValidateURL(subject); err != nil {
		return reply, err
	}
	plan, err := workflow.Compile(catalogue, req.Name, req.Inputs)
	if err != nil {
		return reply, err
	}
	run := protocol.Run{
		ID: rand.Text()[:idSize], StationID: st.ID, Workflow: action.ID, Digest: action.Digest,
		Agent: st.Agent, Subject: subject, Title: action.Title, State: "running", Started: time.Now().Unix(),
	}
	for _, step := range plan.Steps {
		run.Steps = append(run.Steps, step.Target.Title)
	}
	if err := c.db.SaveRun(run, true); err != nil {
		return reply, err
	}
	if c.running == nil {
		c.running = make(map[string]activeRun)
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	c.running[run.ID] = activeRun{req.Grant, cancel}
	c.workers.Go(func() {
		defer cancel(nil)
		c.execute(ctx, run, req.Grant, plan)
	})
	return protocol.Reply{Run: &run}, nil
}

func (c *service) execute(ctx context.Context, run protocol.Run, grant string, plan workflow.Plan) {
	var providerErr error
	outputs, err := plan.Run(ctx, func(ctx context.Context, step workflow.Step, inputs map[string]string) (map[string]string, error) {
		// Disabling deletes the grant; a later enable/approval has a new ID.
		ref, err := c.db.CredentialRef(run.StationID, run.Workflow, grant)
		if err != nil {
			return nil, err
		}
		run.Current++
		if err := c.db.SaveRun(run, false); err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		result, err := reviewStep(ctx, &run, step, inputs, ref)
		providerErr = err
		return result, err
	})
	c.pluginsMu.Lock()
	defer c.pluginsMu.Unlock()
	delete(c.running, run.ID)
	switch {
	case errors.Is(context.Cause(ctx), errInterrupted):
		run.State = "interrupted"
	case ctx.Err() != nil:
		run.State = "cancelled"
	case err != nil:
		run.State, run.Report = "failed", termtext.SingleLine(err.Error())
		if providerErr != nil {
			run.Report += ": " + termtext.SingleLine(providerErr.Error())
		}
	default:
		run.State, run.Report = "completed", termtext.Multiline(outputs["findings"])
	}
	if err := c.db.SaveRun(run, false); err != nil {
		log.Printf("cannot persist workflow completion %s: %v", run.ID, err)
	}
}
