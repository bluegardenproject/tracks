package team

import (
	"slices"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

// plan adds assignments or replaces queued ones. The plan is checked as a
// whole graph, so one bad brief rejects the batch.
func plan(t *protocol.Team, sender string, cmd protocol.TeamCommand) error {
	if sender != Main {
		return fail(ErrForbidden, "only main plans")
	}
	if err := only(cmd, func(c *protocol.TeamCommand) { c.Version, c.Reason, c.Briefs = 0, "", nil }); err != nil {
		return err
	}
	if cmd.Version != t.Version {
		return fail(ErrConflict, "plan is for version %d, team is at %d", cmd.Version, t.Version)
	}
	if len(t.History) >= MaxPlans {
		return fail(ErrCapacity, "team has used its %d plans", MaxPlans)
	}
	if err := text("reason", cmd.Reason, MaxText); err != nil {
		return err
	}
	if len(cmd.Briefs) == 0 {
		return fail(ErrInvalid, "a plan needs at least one brief")
	}
	briefs := cloneBriefs(cmd.Briefs)
	seen := make(map[string]bool, len(briefs))
	for _, b := range briefs {
		if err := checkBrief(b); err != nil {
			return err
		}
		if seen[b.ID] {
			return fail(ErrInvalid, "brief %s appears twice", b.ID)
		}
		seen[b.ID] = true
	}
	for _, b := range briefs {
		if a := find(t, b.ID); a != nil {
			if a.State != StateQueued || a.Session != "" {
				return fail(ErrState, "assignment %s is %s and can no longer be replaced", b.ID, a.State)
			}
			a.Brief = b
			continue
		}
		t.Assignments = append(t.Assignments, protocol.Assignment{Brief: b, State: StateQueued})
	}
	if len(t.Assignments) > t.Budget {
		return fail(ErrCapacity, "plan needs %d assignment IDs, budget is %d", len(t.Assignments), t.Budget)
	}
	if err := checkGraph(t, briefs); err != nil {
		return err
	}
	t.Version++
	t.History = append(t.History, protocol.PlanChange{Version: t.Version, Reason: cmd.Reason, Briefs: cloneBriefs(briefs)})
	return nil
}

func checkBrief(b protocol.Brief) error {
	if len(b.ID) > MaxIDLen || !idPattern.MatchString(b.ID) {
		return fail(ErrInvalid, "brief ID %s must be lowercase kebab-case, at most %d characters", quote(b.ID), MaxIDLen)
	}
	if b.ID == Main || b.ID == User {
		return fail(ErrInvalid, "brief ID %s is reserved", b.ID)
	}
	if b.Role != RoleSide && b.Role != RoleTrain {
		return fail(ErrInvalid, "brief %s has role %s, want %s or %s", b.ID, quote(b.Role), RoleSide, RoleTrain)
	}
	if err := text("objective of "+b.ID, b.Objective, MaxText); err != nil {
		return err
	}
	if err := text("criteria of "+b.ID, b.Criteria, MaxText); err != nil {
		return err
	}
	if len(b.Needs) > MaxNeeds {
		return fail(ErrInvalid, "brief %s needs more than %d assignments", b.ID, MaxNeeds)
	}
	for i, n := range b.Needs {
		if n == b.ID {
			return fail(ErrInvalid, "brief %s needs itself", b.ID)
		}
		if slices.Contains(b.Needs[:i], n) {
			return fail(ErrInvalid, "brief %s lists need %s twice", b.ID, quote(n))
		}
	}
	return nil
}

// checkGraph rejects needs the batch points at that do not exist or can never
// be accepted, and any cycle among all assignments.
func checkGraph(t *protocol.Team, batch []protocol.Brief) error {
	for _, b := range batch {
		for _, n := range b.Needs {
			a := find(t, n)
			if a == nil {
				return fail(ErrInvalid, "brief %s needs unknown assignment %s", b.ID, quote(n))
			}
			if a.State == StateFailed || a.State == StateCancelled {
				return fail(ErrState, "brief %s needs %s, which is %s and can never be accepted", b.ID, n, a.State)
			}
		}
	}
	const visiting, done = 1, 2
	mark := make(map[string]int, len(t.Assignments))
	var visit func(id string) string
	visit = func(id string) string {
		switch mark[id] {
		case visiting:
			return id
		case done:
			return ""
		}
		mark[id] = visiting
		if a := find(t, id); a != nil {
			for _, n := range a.Needs {
				if hit := visit(n); hit != "" {
					return hit
				}
			}
		}
		mark[id] = done
		return ""
	}
	for _, a := range t.Assignments {
		if hit := visit(a.ID); hit != "" {
			return fail(ErrInvalid, "needs form a cycle through %s", hit)
		}
	}
	return nil
}
