package team

import "github.com/bluegardenproject/tracks/packages/protocol"

// report moves the sender from running to reported with its evidence. Core
// supplies the revision it observed.
func report(t *protocol.Team, sender string, cmd protocol.TeamCommand) error {
	a, err := runner(t, sender)
	if err != nil {
		return err
	}
	err = only(cmd, func(c *protocol.TeamCommand) {
		c.Text, c.Revision = "", ""
		if c.Assignment == sender {
			c.Assignment = ""
		}
	})
	if err != nil {
		return err
	}
	if err := text("evidence", cmd.Text, MaxText); err != nil {
		return err
	}
	if err := revision(cmd.Revision); err != nil {
		return err
	}
	if q, ok := openFor(t, a.ID); ok {
		return fail(ErrState, "question %d involving %s is unanswered; answer it, or have main cancel the assignment", q.Number, a.ID)
	}
	a.State = StateReported
	a.Revision = cmd.Revision
	a.Evidence = cmd.Text
	return nil
}

// accept settles a reported assignment at the revision main checked.
func accept(t *protocol.Team, sender string, cmd protocol.TeamCommand) error {
	if sender != Main {
		return fail(ErrForbidden, "only main accepts")
	}
	if err := only(cmd, func(c *protocol.TeamCommand) { c.Assignment, c.Revision = "", "" }); err != nil {
		return err
	}
	a := find(t, cmd.Assignment)
	if a == nil {
		return fail(ErrInvalid, "unknown assignment %s", quote(cmd.Assignment))
	}
	if a.State != StateReported {
		return fail(ErrState, "assignment %s is %s, not reported", a.ID, a.State)
	}
	if cmd.Revision == "" || a.Revision == "" || cmd.Revision != a.Revision {
		return fail(ErrConflict, "assignment %s was reported at a different revision", a.ID)
	}
	for _, e := range openEvents(t) {
		if e.Kind == KindDecision {
			return fail(ErrState, "decision %d still waits for the user", e.Number)
		}
	}
	a.State = StateAccepted
	return nil
}

// cancel ends an assignment that has not finished. Its session stays until
// Core releases it.
func cancel(t *protocol.Team, sender string, cmd protocol.TeamCommand) error {
	if sender != Main && sender != User {
		return fail(ErrForbidden, "only main or the user cancels")
	}
	if err := only(cmd, func(c *protocol.TeamCommand) { c.Assignment = "" }); err != nil {
		return err
	}
	a := find(t, cmd.Assignment)
	if a == nil {
		return fail(ErrInvalid, "unknown assignment %s", quote(cmd.Assignment))
	}
	switch a.State {
	case StateQueued, StateRunning, StateReported:
		a.State = StateCancelled
		return nil
	}
	return fail(ErrState, "assignment %s is %s and cannot be cancelled", a.ID, a.State)
}
