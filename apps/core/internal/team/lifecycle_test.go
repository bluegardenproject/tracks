package team

import (
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

func TestReportMovesRunningToReported(t *testing.T) {
	tm := running(t, "a")
	ok(t, tm, "a", OpReport, protocol.TeamCommand{Text: "all green", Revision: "abc123", Key: "ignored"})
	a := find(tm, "a")
	if a.State != StateReported || a.Evidence != "all green" || a.Revision != "abc123" || a.Session != "session-a" {
		t.Fatalf("bad report: %+v", a)
	}
	refuse(t, ErrState, tm, "a", OpReport, reportCmd("abc124"))
}

func TestReportRules(t *testing.T) {
	tm := running(t, "a")
	plan1(t, tm, brief("queued"))
	for _, sender := range []string{Main, User, "ghost", "", "track"} {
		refuse(t, ErrForbidden, tm, sender, OpReport, reportCmd("r1"))
	}
	refuse(t, ErrState, tm, "queued", OpReport, reportCmd("r1"))
	for _, st := range []string{StateAccepted, StateFailed, StateCancelled} {
		find(tm, "queued").State = st
		refuse(t, ErrState, tm, "queued", OpReport, reportCmd("r1"))
	}
	for name, cmd := range map[string]protocol.TeamCommand{
		"no evidence":      {Revision: "r1"},
		"blank evidence":   {Text: " \n", Revision: "r1"},
		"long evidence":    {Text: strings.Repeat("e", MaxText+1), Revision: "r1"},
		"unsafe evidence":  {Text: "e\x1b[0m", Revision: "r1"},
		"no revision":      {Text: "e"},
		"spaced revision":  {Text: "e", Revision: "r 1"},
		"newline revision": {Text: "e", Revision: "r1\n"},
		"long revision":    {Text: "e", Revision: strings.Repeat("r", 129)},
		"other assignment": {Text: "e", Revision: "r1", Assignment: "b"},
		"stray decision":   {Text: "e", Revision: "r1", ReplyTo: 1},
		"stray options":    {Text: "e", Revision: "r1", Options: []string{"x"}},
		"stray briefs":     {Text: "e", Revision: "r1", Briefs: []protocol.Brief{brief("x")}},
	} {
		t.Run(name, func(t *testing.T) { refuse(t, ErrInvalid, tm, "a", OpReport, cmd) })
	}
	ok(t, tm, "a", OpReport, protocol.TeamCommand{Text: strings.Repeat("e", MaxText), Revision: strings.Repeat("r", 128), Assignment: "a"})
}

func TestReportWaitsForUnansweredQuestions(t *testing.T) {
	tm := running(t, "a", "b")
	ok(t, tm, "a", OpSend, msg(Main, KindQuestion, "asked by a"))
	refuse(t, ErrState, tm, "a", OpReport, reportCmd("a1"))
	ok(t, tm, "b", OpReport, reportCmd("b1"))
	ok(t, tm, Main, OpSend, protocol.TeamCommand{To: "a", Kind: KindAnswer, Text: "go", ReplyTo: 1})
	ok(t, tm, Main, OpSend, msg("a", KindQuestion, "asked to a"))
	refuse(t, ErrState, tm, "a", OpReport, reportCmd("a1"))
	ok(t, tm, "a", OpSend, protocol.TeamCommand{To: Main, Kind: KindAnswer, Text: "done", ReplyTo: 3})
	ok(t, tm, "a", OpReport, reportCmd("a1"))
}

func TestAcceptRules(t *testing.T) {
	tm := running(t, "a", "b")
	plan1(t, tm, brief("queued"))
	ok(t, tm, "a", OpReport, reportCmd("a1"))
	accept := protocol.TeamCommand{Assignment: "a", Revision: "a1"}

	for _, sender := range []string{User, "a", "b", "ghost", "", "track"} {
		refuse(t, ErrForbidden, tm, sender, OpAccept, accept)
	}
	refuse(t, ErrInvalid, tm, Main, OpAccept, protocol.TeamCommand{Assignment: "ghost", Revision: "a1"})
	refuse(t, ErrInvalid, tm, Main, OpAccept, protocol.TeamCommand{Revision: "a1"})
	refuse(t, ErrState, tm, Main, OpAccept, protocol.TeamCommand{Assignment: "b", Revision: "a1"})
	refuse(t, ErrState, tm, Main, OpAccept, protocol.TeamCommand{Assignment: "queued", Revision: "a1"})
	refuse(t, ErrConflict, tm, Main, OpAccept, protocol.TeamCommand{Assignment: "a", Revision: "a2"})
	refuse(t, ErrConflict, tm, Main, OpAccept, protocol.TeamCommand{Assignment: "a"})
	refuse(t, ErrInvalid, tm, Main, OpAccept, protocol.TeamCommand{Assignment: "a", Revision: "a1", Text: "ok"})
	ok(t, tm, Main, OpAccept, accept)
	if a := find(tm, "a"); a.State != StateAccepted || a.Session != "session-a" || a.Revision != "a1" {
		t.Fatalf("bad accept: %+v", a)
	}
	refuse(t, ErrState, tm, Main, OpAccept, accept)
}

func TestAcceptNeedsReportedRevisionToBeSet(t *testing.T) {
	tm := running(t, "a")
	find(tm, "a").State = StateReported
	refuse(t, ErrConflict, tm, Main, OpAccept, protocol.TeamCommand{Assignment: "a"})
	refuse(t, ErrConflict, tm, Main, OpAccept, protocol.TeamCommand{Assignment: "a", Revision: "x"})
}

func TestAcceptWaitsForHumanDecisions(t *testing.T) {
	tm := running(t, "a")
	ok(t, tm, "a", OpReport, reportCmd("a1"))
	ok(t, tm, Main, OpSend, protocol.TeamCommand{To: User, Kind: KindDecision, Text: "merge?", Options: []string{"yes", "no"}})
	accept := protocol.TeamCommand{Assignment: "a", Revision: "a1"}
	refuse(t, ErrState, tm, Main, OpAccept, accept)
	ok(t, tm, User, OpAnswer, protocol.TeamCommand{Text: "yes", ReplyTo: 1})
	ok(t, tm, Main, OpAccept, accept)
}

func TestCancelRules(t *testing.T) {
	tm := running(t, "run")
	plan1(t, tm, brief("queued"), brief("rep"), brief("acc"), brief("bad"), brief("gone"))
	find(tm, "rep").State, find(tm, "rep").Session = StateReported, "session-rep"
	find(tm, "acc").State = StateAccepted
	find(tm, "bad").State = StateFailed
	find(tm, "gone").State = StateCancelled
	cancelCmd := func(id string) protocol.TeamCommand { return protocol.TeamCommand{Assignment: id} }

	for _, sender := range []string{"run", "queued", "ghost", "", "track"} {
		refuse(t, ErrForbidden, tm, sender, OpCancel, cancelCmd("queued"))
	}
	refuse(t, ErrInvalid, tm, Main, OpCancel, cancelCmd(""))
	refuse(t, ErrInvalid, tm, User, OpCancel, cancelCmd("ghost"))
	refuse(t, ErrInvalid, tm, Main, OpCancel, protocol.TeamCommand{Assignment: "queued", Text: "why"})
	for _, id := range []string{"acc", "bad", "gone"} {
		refuse(t, ErrState, tm, Main, OpCancel, cancelCmd(id))
	}
	ok(t, tm, Main, OpCancel, cancelCmd("queued"))
	ok(t, tm, User, OpCancel, cancelCmd("run"))
	ok(t, tm, Main, OpCancel, cancelCmd("rep"))
	refuse(t, ErrState, tm, User, OpCancel, cancelCmd("run"))
	if find(tm, "run").Session != "session-run" || find(tm, "rep").Session != "session-rep" {
		t.Fatal("cancel dropped a session")
	}
	for _, id := range []string{"queued", "run", "rep"} {
		if state(tm, id) != StateCancelled {
			t.Fatalf("%s is %s", id, state(tm, id))
		}
	}
}

func TestCancelledSessionKeepsItsSlotUntilReleased(t *testing.T) {
	tm := newTeam()
	tm.Limit = 1
	plan1(t, tm, brief("a"), brief("b"))
	start(t, tm, "a")
	ok(t, tm, User, OpCancel, protocol.TeamCommand{Assignment: "a"})
	if got := Ready(tm); len(got) != 0 {
		t.Fatalf("cancelled assignment still holds its PTY: %v", got)
	}
	release(tm, "a")
	if got := Ready(tm); len(got) != 1 || got[0] != "b" {
		t.Fatalf("got %v", got)
	}
}

func TestCancelledDependencyBlocksUntilReplanned(t *testing.T) {
	tm := newTeam()
	plan1(t, tm, brief("a"), brief("b", "a"))
	ok(t, tm, Main, OpCancel, protocol.TeamCommand{Assignment: "a"})
	if got := Ready(tm); len(got) != 0 {
		t.Fatalf("b can never start: %v", got)
	}
	ok(t, tm, Main, OpPlan, protocol.TeamCommand{Version: 1, Reason: "drop a", Briefs: []protocol.Brief{brief("b")}})
	if got := Ready(tm); len(got) != 1 || got[0] != "b" {
		t.Fatalf("got %v", got)
	}
}

func TestUnknownOperationAndTeam(t *testing.T) {
	tm := newTeam()
	refuse(t, ErrInvalid, tm, Main, "team_merge", protocol.TeamCommand{})
	refuse(t, ErrInvalid, tm, Main, "", protocol.TeamCommand{})
	if err := Apply(nil, Main, OpPlan, protocol.TeamCommand{}); err == nil {
		t.Fatal("nil team accepted")
	}
	noMain := &protocol.Team{Limit: 3, Budget: 8}
	refuse(t, ErrInvalid, noMain, Main, OpPlan, protocol.TeamCommand{Reason: "r", Briefs: []protocol.Brief{brief("a")}})
}
