package team

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

var pool = []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"}

func pick[T any](r *rand.Rand, xs []T) T { return xs[r.IntN(len(xs))] }

// inState picks an assignment in one of the states, or "" when none is.
func inState(r *rand.Rand, tm *protocol.Team, states ...string) string {
	var ids []string
	for _, a := range tm.Assignments {
		if slices.Contains(states, a.State) {
			ids = append(ids, a.ID)
		}
	}
	if len(ids) == 0 {
		return ""
	}
	return pick(r, ids)
}

func randomCommand(r *rand.Rand, tm *protocol.Team) (string, string, protocol.TeamCommand) {
	senders := append([]string{Main, Main, User, "track", "ghost"}, pool...)
	sender := pick(r, senders)
	switch pick(r, []string{OpPlan, OpPlan, OpSend, OpSend, OpSend, OpAnswer, OpReport, OpReport, OpAccept, OpAccept, OpAccept, OpCancel, "team_bogus"}) {
	case OpPlan:
		cmd := protocol.TeamCommand{Version: tm.Version, Reason: "replan"}
		if r.IntN(10) == 0 {
			cmd.Version = r.IntN(20)
		}
		for range 1 + r.IntN(3) {
			b := brief(pick(r, pool))
			for range r.IntN(3) {
				b.Needs = append(b.Needs, pick(r, pool))
			}
			if r.IntN(8) == 0 {
				b.Role = "bogus"
			}
			cmd.Briefs = append(cmd.Briefs, b)
		}
		return sender, OpPlan, cmd
	case OpSend:
		cmd := protocol.TeamCommand{To: pick(r, append([]string{Main, User}, pool...)), Kind: pick(r, []string{KindMessage, KindQuestion, KindAnswer, KindDecision, "x"}), Text: "t"}
		if cmd.Kind == KindAnswer || r.IntN(10) == 0 {
			cmd.ReplyTo = r.IntN(len(tm.Messages) + 2)
		}
		if cmd.Kind == KindDecision || r.IntN(10) == 0 {
			cmd.Options = []string{"yes", "no", "later"}[:2+r.IntN(2)]
		}
		if cmd.Kind == KindDecision && r.IntN(2) == 0 {
			cmd.To = User
			sender = Main
		}
		return sender, OpSend, cmd
	case OpAnswer:
		cmd := protocol.TeamCommand{Text: pick(r, []string{"yes", "no", "later", "x"}), ReplyTo: r.IntN(len(tm.Messages) + 2)}
		if r.IntN(3) > 0 {
			sender = User
		}
		if pending := Pending(tm); len(pending) > 0 && r.IntN(3) > 0 {
			d := pick(r, pending)
			cmd = protocol.TeamCommand{Text: pick(r, d.Options), ReplyTo: d.Number}
		}
		return sender, OpAnswer, cmd
	case OpReport:
		if id := inState(r, tm, StateRunning); id != "" && r.IntN(4) > 0 {
			sender = id
		}
		return sender, OpReport, protocol.TeamCommand{Text: "evidence", Revision: fmt.Sprintf("rev%d", r.IntN(3))}
	case OpAccept:
		id := pick(r, pool)
		if reported := inState(r, tm, StateReported); reported != "" && r.IntN(4) > 0 {
			id = reported
		}
		rev := fmt.Sprintf("rev%d", r.IntN(3))
		if a := find(tm, id); a != nil && r.IntN(4) > 0 {
			rev = a.Revision
		}
		if r.IntN(3) > 0 {
			sender = Main
		}
		return sender, OpAccept, protocol.TeamCommand{Assignment: id, Revision: rev}
	case OpCancel:
		if r.IntN(3) > 0 {
			sender = pick(r, []string{Main, User})
		}
		id := pick(r, pool)
		if live := inState(r, tm, StateQueued, StateRunning, StateReported); live != "" && r.IntN(3) > 0 {
			id = live
		}
		return sender, OpCancel, protocol.TeamCommand{Assignment: id}
	}
	return sender, "team_bogus", protocol.TeamCommand{}
}

// core plays the parts of Core that this package leaves out.
func core(r *rand.Rand, tm *protocol.Team) {
	for _, id := range Ready(tm) {
		if r.IntN(3) == 0 {
			continue
		}
		a := find(tm, id)
		if r.IntN(10) == 0 {
			a.State = StateFailed
			continue
		}
		a.State, a.Session = StateRunning, "session-"+id
	}
	for i := range tm.Assignments {
		a := &tm.Assignments[i]
		if a.State == StateRunning && r.IntN(40) == 0 {
			a.State = StateFailed
		}
		if a.Session != "" && a.State != StateRunning && a.State != StateQueued && r.IntN(3) == 0 {
			a.Session = ""
		}
	}
}

func TestRandomSequencesKeepInvariants(t *testing.T) {
	sentinels := []error{ErrForbidden, ErrInvalid, ErrConflict, ErrState, ErrCapacity}
	applied := map[string]int{}
	for seed := range uint64(150) {
		r := rand.New(rand.NewPCG(seed, 7))
		tm := newTeam()
		for step := range 160 {
			core(r, tm)
			sender, op, cmd := randomCommand(r, tm)
			err := apply(t, tm, sender, op, cmd)
			if err == nil {
				applied[op]++
			} else if !slices.ContainsFunc(sentinels, func(s error) bool { return errors.Is(err, s) }) {
				t.Fatalf("seed %d step %d: %s by %s returned an unclassified error: %v", seed, step, op, sender, err)
			}
			held := 0
			for _, a := range tm.Assignments {
				if a.Session != "" {
					held++
				}
			}
			ready := Ready(tm)
			if len(ready) > max(tm.Limit-held, 0) {
				t.Fatalf("seed %d step %d: %d ready with %d held", seed, step, len(ready), held)
			}
			for _, id := range ready {
				a := find(tm, id)
				if a.State != StateQueued || a.Session != "" {
					t.Fatalf("seed %d step %d: %s is not startable", seed, step, id)
				}
				for _, n := range a.Needs {
					if state(tm, n) != StateAccepted {
						t.Fatalf("seed %d step %d: %s ready before %s is accepted", seed, step, id, n)
					}
				}
			}
			for _, p := range Pending(tm) {
				if p.Kind != KindDecision || p.To != User || answered(tm, p.Number) {
					t.Fatalf("seed %d step %d: bad pending %+v", seed, step, p)
				}
			}
		}
	}
	for _, op := range []string{OpPlan, OpSend, OpAnswer, OpReport, OpAccept, OpCancel} {
		if applied[op] < 10 {
			t.Errorf("random run only applied %s %d times; widen the generator", op, applied[op])
		}
	}
	t.Logf("applied: %v", applied)
}
