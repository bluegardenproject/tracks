// Package team holds the pure decisions behind a Main Track's delegation
// ledger: who may plan, message, report, accept or cancel, which assignments
// may start next, and which human decisions wait for the user. It does no IO
// and takes no locks. Core owns persistence, snapshots, identity, sessions and
// agent launch; it passes the sender it derived from the caller's key.
package team

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

// Senders and reserved IDs. An assignment ID is never one of these.
const (
	Main = "main"
	User = "user"
)

const (
	RoleSide  = "side"
	RoleTrain = "train"
)

// Assignment states. Core owns queued->running, running->failed and the
// Session field; this package owns every other transition.
const (
	StateQueued    = "queued"
	StateRunning   = "running"
	StateReported  = "reported"
	StateAccepted  = "accepted"
	StateFailed    = "failed"
	StateCancelled = "cancelled"
)

const (
	KindMessage  = "message"
	KindQuestion = "question"
	KindAnswer   = "answer"
	KindDecision = "decision"
)

const (
	OpPlan   = "team_plan"
	OpSend   = "team_send"
	OpAnswer = "team_answer"
	OpReport = "team_report"
	OpAccept = "team_accept"
	OpCancel = "team_cancel"
)

// Bounds. Text sizes are in bytes.
const (
	MaxMessages = 128
	MaxPlans    = 16
	MaxText     = 4096
	MaxIDLen    = 32
	MaxNeeds    = 8
	MinOptions  = 2
	MaxOptions  = 6
	MaxOption   = 128
	maxRevision = 128
)

// Every error from Apply wraps one of these.
var (
	ErrForbidden = errors.New("not permitted")
	ErrInvalid   = errors.New("invalid command")
	ErrConflict  = errors.New("stale version or revision")
	ErrState     = errors.New("wrong state")
	ErrCapacity  = errors.New("over capacity")
)

func fail(kind error, format string, args ...any) error {
	return fmt.Errorf("%w: %s", kind, fmt.Sprintf(format, args...))
}

// Apply runs one operation for sender. It changes t only when it returns nil:
// it works on a copy, and nothing it stores aliases cmd. Sender must be
// supplied by Core, never read from the payload; cmd.Key is ignored.
func Apply(t *protocol.Team, sender, op string, cmd protocol.TeamCommand) error {
	if t == nil {
		return fail(ErrInvalid, "no team")
	}
	if strings.TrimSpace(t.Main) == "" {
		return fail(ErrInvalid, "team has no main")
	}
	c := clone(t)
	var err error
	switch op {
	case OpPlan:
		err = plan(&c, sender, cmd)
	case OpSend:
		err = send(&c, sender, cmd)
	case OpAnswer:
		err = answer(&c, sender, cmd)
	case OpReport:
		err = report(&c, sender, cmd)
	case OpAccept:
		err = accept(&c, sender, cmd)
	case OpCancel:
		err = cancel(&c, sender, cmd)
	default:
		err = fail(ErrInvalid, "unknown operation %s", quote(op))
	}
	if err != nil {
		return err
	}
	*t = c
	return nil
}

// Ready lists the queued assignments Core may start now, in plan order: every
// need accepted, and no more than Limit assignments holding a session. An
// assignment keeps its session, reported or accepted included, until Core
// releases it, so it counts against the limit until then.
func Ready(t *protocol.Team) []string {
	out := []string{}
	if t == nil {
		return out
	}
	held := 0
	state := make(map[string]string, len(t.Assignments))
	for _, a := range t.Assignments {
		state[a.ID] = a.State
		if a.Session != "" {
			held++
		}
	}
	free := t.Limit - held
	for _, a := range t.Assignments {
		if len(out) >= free {
			break
		}
		if a.State != StateQueued || a.Session != "" {
			continue
		}
		if slices.ContainsFunc(a.Needs, func(id string) bool { return state[id] != StateAccepted }) {
			continue
		}
		out = append(out, a.ID)
	}
	return out
}

// Pending lists the decisions the user has not answered, oldest first. It
// returns copies.
func Pending(t *protocol.Team) []protocol.RelayEvent {
	out := []protocol.RelayEvent{}
	if t == nil {
		return out
	}
	for _, m := range openEvents(t) {
		if m.Kind == KindDecision {
			m.Options = slices.Clone(m.Options)
			out = append(out, m)
		}
	}
	return out
}

func clone(t *protocol.Team) protocol.Team {
	c := *t
	c.Assignments = slices.Clone(t.Assignments)
	for i := range c.Assignments {
		c.Assignments[i].Needs = slices.Clone(c.Assignments[i].Needs)
	}
	c.History = slices.Clone(t.History)
	for i := range c.History {
		c.History[i].Briefs = cloneBriefs(c.History[i].Briefs)
	}
	c.Messages = slices.Clone(t.Messages)
	for i := range c.Messages {
		c.Messages[i].Options = slices.Clone(c.Messages[i].Options)
	}
	return c
}

func cloneBrief(b protocol.Brief) protocol.Brief {
	b.Needs = slices.Clone(b.Needs)
	if len(b.Needs) == 0 {
		b.Needs = nil
	}
	return b
}

func cloneBriefs(in []protocol.Brief) []protocol.Brief {
	if in == nil {
		return nil
	}
	out := make([]protocol.Brief, len(in))
	for i, b := range in {
		out[i] = cloneBrief(b)
	}
	return out
}

func find(t *protocol.Team, id string) *protocol.Assignment {
	for i := range t.Assignments {
		if t.Assignments[i].ID == id {
			return &t.Assignments[i]
		}
	}
	return nil
}

func live(t *protocol.Team, id string) bool {
	if id == Main || id == User {
		return true
	}
	a := find(t, id)
	return a != nil && a.State == StateRunning
}

// runner returns the running assignment that sender names, or why it is not one.
func runner(t *protocol.Team, sender string) (*protocol.Assignment, error) {
	if sender == Main || sender == User {
		return nil, fail(ErrForbidden, "only a running assignment may do this")
	}
	a := find(t, sender)
	if a == nil {
		return nil, fail(ErrForbidden, "unknown sender %s", quote(sender))
	}
	if a.State != StateRunning {
		return nil, fail(ErrState, "assignment %s is %s, not running", a.ID, a.State)
	}
	return a, nil
}

// only rejects a command that sets a field the operation does not use. keep
// clears the fields the operation uses; Key is Core's and never counts.
func only(cmd protocol.TeamCommand, keep func(*protocol.TeamCommand)) error {
	cmd.Key = ""
	keep(&cmd)
	if len(cmd.Briefs) == 0 {
		cmd.Briefs = nil
	}
	if len(cmd.Options) == 0 {
		cmd.Options = nil
	}
	if !reflect.ValueOf(cmd).IsZero() {
		return fail(ErrInvalid, "command sets fields this operation does not use")
	}
	return nil
}
