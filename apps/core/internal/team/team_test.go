package team

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

func newTeam() *protocol.Team {
	return &protocol.Team{Main: "track", Limit: 3, Budget: 8}
}

func brief(id string, needs ...string) protocol.Brief {
	return protocol.Brief{ID: id, Role: RoleSide, Objective: "do " + id, Criteria: "tests for " + id, Needs: needs}
}

func snapshot(t *testing.T, tm *protocol.Team) string {
	t.Helper()
	b, err := json.Marshal(tm)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// apply runs an operation and checks what must hold for every outcome: a
// failure leaves the team untouched and a success keeps its invariants.
func apply(t *testing.T, tm *protocol.Team, sender, op string, cmd protocol.TeamCommand) error {
	t.Helper()
	before := snapshot(t, tm)
	var prev protocol.Team
	if err := json.Unmarshal([]byte(before), &prev); err != nil {
		t.Fatal(err)
	}
	err := Apply(tm, sender, op, cmd)
	if err != nil {
		if after := snapshot(t, tm); after != before {
			t.Fatalf("%s by %s failed (%v) but changed the team:\nbefore %s\nafter  %s", op, sender, err, before, after)
		}
		return err
	}
	checkInvariants(t, &prev, tm)
	return nil
}

func ok(t *testing.T, tm *protocol.Team, sender, op string, cmd protocol.TeamCommand) {
	t.Helper()
	if err := apply(t, tm, sender, op, cmd); err != nil {
		t.Fatalf("%s by %s: %v", op, sender, err)
	}
}

func refuse(t *testing.T, want error, tm *protocol.Team, sender, op string, cmd protocol.TeamCommand) {
	t.Helper()
	err := apply(t, tm, sender, op, cmd)
	if !errors.Is(err, want) {
		t.Fatalf("%s by %s: got %v, want %v", op, sender, err, want)
	}
}

func plan1(t *testing.T, tm *protocol.Team, briefs ...protocol.Brief) {
	t.Helper()
	ok(t, tm, Main, OpPlan, protocol.TeamCommand{Version: tm.Version, Reason: "plan", Briefs: briefs})
}

// start plays Core: it launches a queued assignment.
func start(t *testing.T, tm *protocol.Team, id string) {
	t.Helper()
	a := find(tm, id)
	if a == nil || a.State != StateQueued {
		t.Fatalf("cannot start %s", id)
	}
	a.State, a.Session = StateRunning, "session-"+id
}

// release plays Core: it retires a session once the assignment has ended.
func release(tm *protocol.Team, id string) { find(tm, id).Session = "" }

func state(tm *protocol.Team, id string) string { return find(tm, id).State }

func msg(to, kind, text string) protocol.TeamCommand {
	return protocol.TeamCommand{To: to, Kind: kind, Text: text}
}

func reportCmd(rev string) protocol.TeamCommand {
	return protocol.TeamCommand{Text: "tests pass", Revision: rev}
}

func checkInvariants(t *testing.T, before, tm *protocol.Team) {
	t.Helper()
	fatal := func(format string, args ...any) {
		t.Helper()
		t.Fatalf("%s\nteam: %s", fmt.Sprintf(format, args...), snapshot(t, tm))
	}
	if tm.Version != len(tm.History) {
		fatal("version %d but %d plans", tm.Version, len(tm.History))
	}
	if len(tm.History) > MaxPlans {
		fatal("too many plans")
	}
	for i, h := range tm.History {
		if h.Version != i+1 || strings.TrimSpace(h.Reason) == "" || len(h.Briefs) == 0 {
			fatal("bad history entry %d", i)
		}
	}
	if len(before.History) > len(tm.History) || len(before.History) > 0 && snapshotOf(before.History) != snapshotOf(tm.History[:len(before.History)]) {
		fatal("history was rewritten")
	}
	if len(tm.Assignments) > tm.Budget {
		fatal("over budget")
	}
	ids := map[string]protocol.Assignment{}
	for _, a := range tm.Assignments {
		if _, dup := ids[a.ID]; dup || !idPattern.MatchString(a.ID) || len(a.ID) > MaxIDLen || a.ID == Main || a.ID == User {
			fatal("bad or duplicate ID %q", a.ID)
		}
		ids[a.ID] = a
		switch a.State {
		case StateQueued, StateRunning, StateReported, StateAccepted, StateFailed, StateCancelled:
		default:
			fatal("bad state %q", a.State)
		}
		if a.Role != RoleSide && a.Role != RoleTrain {
			fatal("bad role %q", a.Role)
		}
	}
	for i, old := range before.Assignments {
		a := tm.Assignments[i]
		if a.ID != old.ID {
			fatal("assignment order changed")
		}
		if old.Session != "" && a.Session != old.Session {
			fatal("session of %s dropped", a.ID)
		}
		if old.State != StateQueued && snapshotOf(a.Brief) != snapshotOf(old.Brief) {
			fatal("started assignment %s was rewritten", a.ID)
		}
	}
	for _, a := range tm.Assignments {
		for _, n := range a.Needs {
			if _, known := ids[n]; !known || n == a.ID {
				fatal("%s needs unknown or itself: %s", a.ID, n)
			}
		}
	}
	left := map[string]bool{}
	for id := range ids {
		left[id] = true
	}
	for progress := true; progress; {
		progress = false
		for id := range left {
			if !slices.ContainsFunc(ids[id].Needs, func(n string) bool { return left[n] }) {
				delete(left, id)
				progress = true
			}
		}
	}
	if len(left) != 0 {
		fatal("dependency cycle among %v", left)
	}
	answers := map[int]bool{}
	for i, m := range tm.Messages {
		if m.Number != i+1 || strings.TrimSpace(m.Text) == "" || len(m.Text) > MaxText || !safeText(m.Text) {
			fatal("bad event %d", i+1)
		}
		if m.Kind == KindAnswer {
			if m.ReplyTo < 1 || m.ReplyTo >= m.Number || answers[m.ReplyTo] {
				fatal("event %d answers nothing or twice", m.Number)
			}
			answers[m.ReplyTo] = true
		}
	}
	if len(tm.Messages)+len(openEvents(tm)) > MaxMessages {
		fatal("answers have no room")
	}
	if len(before.Messages) > len(tm.Messages) || len(before.Messages) > 0 && snapshotOf(before.Messages) != snapshotOf(tm.Messages[:len(before.Messages)]) {
		fatal("events were rewritten")
	}
}

func snapshotOf(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
