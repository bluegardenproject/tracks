package team

import (
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

func TestPlanBuildsGraphAndHistory(t *testing.T) {
	tm := newTeam()
	plan1(t, tm, brief("api"), brief("ui", "api"))
	if tm.Version != 1 || len(tm.Assignments) != 2 || len(tm.History) != 1 {
		t.Fatalf("unexpected team: %s", snapshot(t, tm))
	}
	for _, a := range tm.Assignments {
		if a.State != StateQueued || a.Session != "" {
			t.Fatalf("new assignment %s must be queued without a session", a.ID)
		}
	}
	if h := tm.History[0]; h.Version != 1 || h.Reason != "plan" || len(h.Briefs) != 2 {
		t.Fatalf("bad history: %+v", h)
	}
}

func TestPlanOnlyMainWithCurrentVersion(t *testing.T) {
	tm := newTeam()
	plan1(t, tm, brief("a"))
	start(t, tm, "a")
	cmd := protocol.TeamCommand{Version: 1, Reason: "r", Briefs: []protocol.Brief{brief("b")}}
	for _, sender := range []string{User, "a", "ghost", "", "track"} {
		refuse(t, ErrForbidden, tm, sender, OpPlan, cmd)
	}
	for _, v := range []int{0, 2, -1} {
		stale := cmd
		stale.Version = v
		refuse(t, ErrConflict, tm, Main, OpPlan, stale)
	}
	ok(t, tm, Main, OpPlan, cmd)
}

func TestPlanRejectsBadBriefs(t *testing.T) {
	long := func(n int) string { return strings.Repeat("x", n) }
	with := func(f func(*protocol.Brief)) protocol.Brief {
		b := brief("good")
		f(&b)
		return b
	}
	cases := map[string]protocol.Brief{
		"uppercase":        brief("Api"),
		"underscore":       brief("a_b"),
		"leading hyphen":   brief("-a"),
		"trailing hyphen":  brief("a-"),
		"double hyphen":    brief("a--b"),
		"empty id":         brief(""),
		"space":            brief("a b"),
		"slash":            brief("a/b"),
		"unicode":          brief("é"),
		"33 chars":         brief(long(33)),
		"reserved user":    brief("user"),
		"reserved main":    brief("main"),
		"no role":          with(func(b *protocol.Brief) { b.Role = "" }),
		"unknown role":     with(func(b *protocol.Brief) { b.Role = "main" }),
		"blank objective":  with(func(b *protocol.Brief) { b.Objective = " \n\t" }),
		"blank criteria":   with(func(b *protocol.Brief) { b.Criteria = "" }),
		"objective 4KiB+1": with(func(b *protocol.Brief) { b.Objective = long(MaxText + 1) }),
		"criteria 4KiB+1":  with(func(b *protocol.Brief) { b.Criteria = long(MaxText + 1) }),
		"escape in text":   with(func(b *protocol.Brief) { b.Objective = "hi \x1b[2J" }),
		"carriage return":  with(func(b *protocol.Brief) { b.Criteria = "a\rb" }),
		"bidi override":    with(func(b *protocol.Brief) { b.Objective = "a\u202eb" }),
		"invalid utf8":     with(func(b *protocol.Brief) { b.Objective = "a\xffb" }),
		"unknown need":     brief("good", "ghost"),
		"empty need":       brief("good", ""),
		"duplicate need":   brief("good", "base", "base"),
		"self need":        brief("good", "good"),
		"too many needs":   brief("good", "n1", "n2", "n3", "n4", "n5", "n6", "n7", "n8", "n9"),
		"need is reserved": brief("good", "main"),
		"need not an ID":   brief("good", "Base"),
	}
	for name, b := range cases {
		t.Run(name, func(t *testing.T) {
			tm := newTeam()
			plan1(t, tm, brief("base"))
			refuse(t, ErrInvalid, tm, Main, OpPlan, protocol.TeamCommand{Version: 1, Reason: "r", Briefs: []protocol.Brief{b}})
		})
	}
	tm := newTeam()
	refuse(t, ErrInvalid, tm, Main, OpPlan, protocol.TeamCommand{Reason: "r", Briefs: []protocol.Brief{brief("twice"), brief("twice")}})
}

func TestPlanBounds(t *testing.T) {
	tm := newTeam()
	id32 := strings.Repeat("a", MaxIDLen)
	edge := brief(id32)
	edge.Objective = strings.Repeat("o", MaxText)
	edge.Criteria = strings.Repeat("c", MaxText)
	edge.Objective = edge.Objective[:MaxText-1] + "\n"
	plan1(t, tm, edge)

	for name, cmd := range map[string]protocol.TeamCommand{
		"blank reason":  {Version: 1, Reason: "  ", Briefs: []protocol.Brief{brief("b")}},
		"no reason":     {Version: 1, Briefs: []protocol.Brief{brief("b")}},
		"long reason":   {Version: 1, Reason: strings.Repeat("r", MaxText+1), Briefs: []protocol.Brief{brief("b")}},
		"empty batch":   {Version: 1, Reason: "r"},
		"unsafe reason": {Version: 1, Reason: "r\x00", Briefs: []protocol.Brief{brief("b")}},
		"stray field":   {Version: 1, Reason: "r", Briefs: []protocol.Brief{brief("b")}, Assignment: "a"},
		"stray text":    {Version: 1, Reason: "r", Briefs: []protocol.Brief{brief("b")}, Text: "x"},
	} {
		t.Run(name, func(t *testing.T) { refuse(t, ErrInvalid, tm, Main, OpPlan, cmd) })
	}

	tm.Budget = 2
	plan1(t, tm, brief("b"))
	refuse(t, ErrCapacity, tm, Main, OpPlan, protocol.TeamCommand{Version: 2, Reason: "r", Briefs: []protocol.Brief{brief("c")}})
	plan1(t, tm, brief("b", id32))
}

func TestPlanLimitsPlanCount(t *testing.T) {
	tm := newTeam()
	for range MaxPlans {
		plan1(t, tm, brief("a"))
	}
	if tm.Version != MaxPlans {
		t.Fatalf("version %d", tm.Version)
	}
	refuse(t, ErrCapacity, tm, Main, OpPlan, protocol.TeamCommand{Version: MaxPlans, Reason: "r", Briefs: []protocol.Brief{brief("a")}})
}

func TestPlanRejectsCycles(t *testing.T) {
	tm := newTeam()
	refuse(t, ErrInvalid, tm, Main, OpPlan, protocol.TeamCommand{Reason: "r", Briefs: []protocol.Brief{brief("a", "b"), brief("b", "a")}})
	refuse(t, ErrInvalid, tm, Main, OpPlan, protocol.TeamCommand{Reason: "r", Briefs: []protocol.Brief{brief("a", "c"), brief("b", "a"), brief("c", "b")}})
	plan1(t, tm, brief("a"), brief("b", "a"), brief("c", "b"))
	refuse(t, ErrInvalid, tm, Main, OpPlan, protocol.TeamCommand{Version: 1, Reason: "r", Briefs: []protocol.Brief{brief("a", "c")}})
	plan1(t, tm, brief("c", "a"))
}

func TestPlanForwardReferencesWithinBatch(t *testing.T) {
	tm := newTeam()
	plan1(t, tm, brief("later", "first"), brief("first"))
	if got := Ready(tm); len(got) != 1 || got[0] != "first" {
		t.Fatalf("ready %v", got)
	}
}

func TestPlanReplacesQueuedOnly(t *testing.T) {
	for _, st := range []string{StateRunning, StateReported, StateAccepted, StateFailed, StateCancelled} {
		t.Run(st, func(t *testing.T) {
			tm := newTeam()
			plan1(t, tm, brief("a"))
			tm.Assignments[0].State = st
			refuse(t, ErrState, tm, Main, OpPlan, protocol.TeamCommand{Version: 1, Reason: "r", Briefs: []protocol.Brief{brief("a")}})
		})
	}
	tm := newTeam()
	plan1(t, tm, brief("a"))
	tm.Assignments[0].Session = "launching"
	refuse(t, ErrState, tm, Main, OpPlan, protocol.TeamCommand{Version: 1, Reason: "r", Briefs: []protocol.Brief{brief("a")}})
}

func TestPlanReplacementKeepsPositionAndCoreFields(t *testing.T) {
	tm := newTeam()
	plan1(t, tm, brief("a"), brief("b"), brief("c"))
	tm.Assignments[1].Agent = protocol.Agent{Engine: "claude", Model: "m"}
	tm.Assignments[1].Base = "base"
	repl := brief("b")
	repl.Role, repl.Objective = RoleTrain, "new objective"
	ok(t, tm, Main, OpPlan, protocol.TeamCommand{Version: 1, Reason: "narrow b", Briefs: []protocol.Brief{repl}})
	if tm.Assignments[1].ID != "b" || tm.Assignments[1].Objective != "new objective" || tm.Assignments[1].Role != RoleTrain {
		t.Fatalf("not replaced in place: %s", snapshot(t, tm))
	}
	if a := tm.Assignments[1]; a.Agent.Engine != "claude" || a.Base != "base" || a.State != StateQueued {
		t.Fatalf("replacement dropped Core's fields: %+v", a)
	}
	if len(tm.Assignments) != 3 {
		t.Fatal("replacement must not use a new ID")
	}
}

func TestPlanNeedsMustStillBeAcceptable(t *testing.T) {
	for _, st := range []string{StateFailed, StateCancelled} {
		tm := newTeam()
		plan1(t, tm, brief("a"))
		tm.Assignments[0].State = st
		refuse(t, ErrState, tm, Main, OpPlan, protocol.TeamCommand{Version: 1, Reason: "r", Briefs: []protocol.Brief{brief("b", "a")}})
	}
	for _, st := range []string{StateQueued, StateRunning, StateReported, StateAccepted} {
		tm := newTeam()
		plan1(t, tm, brief("a"))
		tm.Assignments[0].State = st
		plan1(t, tm, brief("b", "a"))
	}
}

func TestPlanIndependentReplanning(t *testing.T) {
	tm := newTeam()
	plan1(t, tm, brief("a"), brief("b", "a"), brief("c"))
	start(t, tm, "a")
	start(t, tm, "c")
	ok(t, tm, "c", OpReport, reportCmd("c1"))
	ok(t, tm, Main, OpAccept, protocol.TeamCommand{Assignment: "c", Revision: "c1"})
	runningA := snapshotOf(*find(tm, "a"))
	acceptedC := snapshotOf(*find(tm, "c"))

	d := brief("d", "c")
	ok(t, tm, Main, OpPlan, protocol.TeamCommand{Version: 1, Reason: "add d", Briefs: []protocol.Brief{d}})
	e := brief("b", "a", "c")
	e.Objective = "b, now also after c"
	ok(t, tm, Main, OpPlan, protocol.TeamCommand{Version: 2, Reason: "b needs c too", Briefs: []protocol.Brief{e}})

	if snapshotOf(*find(tm, "a")) != runningA || snapshotOf(*find(tm, "c")) != acceptedC {
		t.Fatal("replanning touched started work")
	}
	if tm.Version != 3 || len(tm.History) != 3 || tm.History[1].Briefs[0].ID != "d" {
		t.Fatalf("bad history: %s", snapshot(t, tm))
	}
	if got := Ready(tm); len(got) != 1 || got[0] != "d" {
		t.Fatalf("only d may start while a runs, got %v", got)
	}
	ok(t, tm, "a", OpReport, reportCmd("a1"))
	ok(t, tm, Main, OpAccept, protocol.TeamCommand{Assignment: "a", Revision: "a1"})
	if got := Ready(tm); len(got) != 1 || got[0] != "b" {
		t.Fatalf("a and c hold two of three slots until released, got %v", got)
	}
	release(tm, "a")
	release(tm, "c")
	if got := Ready(tm); len(got) != 2 || got[0] != "b" || got[1] != "d" {
		t.Fatalf("got %v", got)
	}
}

func TestPlanRejectedBatchChangesNothing(t *testing.T) {
	tm := newTeam()
	plan1(t, tm, brief("a"))
	bad := brief("c")
	bad.Role = "nope"
	refuse(t, ErrInvalid, tm, Main, OpPlan, protocol.TeamCommand{Version: 1, Reason: "r", Briefs: []protocol.Brief{brief("a", "b"), brief("b"), bad}})
	start(t, tm, "a")
	refuse(t, ErrState, tm, Main, OpPlan, protocol.TeamCommand{Version: 1, Reason: "r", Briefs: []protocol.Brief{brief("new"), brief("a")}})
}

func TestPlanDoesNotAliasPayload(t *testing.T) {
	tm := newTeam()
	b := brief("b", "a")
	cmd := protocol.TeamCommand{Reason: "r", Briefs: []protocol.Brief{brief("a"), b}}
	ok(t, tm, Main, OpPlan, cmd)
	before := snapshot(t, tm)
	cmd.Briefs[1].Needs[0] = "zzz"
	cmd.Briefs[1].Objective = "changed"
	cmd.Briefs[0].ID = "changed"
	cmd.Briefs[0].Needs = append(cmd.Briefs[0].Needs, "q")
	if snapshot(t, tm) != before {
		t.Fatal("team aliases the caller's briefs")
	}
	tm.Assignments[1].Needs[0] = "mutated"
	if tm.History[0].Briefs[1].Needs[0] != "a" {
		t.Fatal("history shares needs with the assignment")
	}
}

func TestApplyDoesNotAliasTeamAcrossCalls(t *testing.T) {
	tm := newTeam()
	plan1(t, tm, brief("a"), brief("b", "a"))
	copyOfTeam := *tm
	before := snapshot(t, tm)
	refuse(t, ErrInvalid, tm, Main, OpCancel, protocol.TeamCommand{Assignment: "ghost"})
	ok(t, tm, Main, OpCancel, protocol.TeamCommand{Assignment: "b"})
	if snapshotOf(copyOfTeam) != before {
		t.Fatal("Apply wrote through slices a previous snapshot shares")
	}
}
