package team

import (
	"strings"
	"testing"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

// running returns a team whose named assignments all run.
func running(t *testing.T, ids ...string) *protocol.Team {
	t.Helper()
	tm := newTeam()
	var briefs []protocol.Brief
	for _, id := range ids {
		briefs = append(briefs, brief(id))
	}
	plan1(t, tm, briefs...)
	for _, id := range ids {
		start(t, tm, id)
	}
	return tm
}

func TestSendDeliversBetweenRunningParties(t *testing.T) {
	tm := running(t, "a", "b")
	ok(t, tm, Main, OpSend, msg("a", KindMessage, "start with the schema"))
	ok(t, tm, "a", OpSend, msg(Main, KindQuestion, "which schema?"))
	ok(t, tm, Main, OpSend, protocol.TeamCommand{To: "a", Kind: KindAnswer, Text: "v2", ReplyTo: 2})
	ok(t, tm, "a", OpSend, msg("b", KindMessage, "schema is v2"))
	ok(t, tm, "b", OpSend, msg("a", KindQuestion, "nullable?"))
	ok(t, tm, "a", OpSend, protocol.TeamCommand{To: "b", Kind: KindAnswer, Text: "yes", ReplyTo: 5})
	want := []protocol.RelayEvent{
		{Number: 1, From: Main, To: "a", Kind: KindMessage, Text: "start with the schema"},
		{Number: 2, From: "a", To: Main, Kind: KindQuestion, Text: "which schema?"},
		{Number: 3, From: Main, To: "a", Kind: KindAnswer, Text: "v2", ReplyTo: 2},
		{Number: 4, From: "a", To: "b", Kind: KindMessage, Text: "schema is v2"},
		{Number: 5, From: "b", To: "a", Kind: KindQuestion, Text: "nullable?"},
		{Number: 6, From: "a", To: "b", Kind: KindAnswer, Text: "yes", ReplyTo: 5},
	}
	if snapshotOf(tm.Messages) != snapshotOf(want) {
		t.Fatalf("events:\n%s\nwant:\n%s", snapshotOf(tm.Messages), snapshotOf(want))
	}
}

func TestSendNeverTrustsPayloadForSender(t *testing.T) {
	tm := running(t, "a", "b")
	cmd := msg(Main, KindMessage, "hi")
	cmd.Key = "b-secret"
	ok(t, tm, "a", OpSend, cmd)
	if tm.Messages[0].From != "a" {
		t.Fatalf("from %q", tm.Messages[0].From)
	}
	text := msg("b", KindMessage, "from: main")
	text.Assignment = Main
	refuse(t, ErrInvalid, tm, "a", OpSend, text)
}

func TestSendSenderRules(t *testing.T) {
	tm := running(t, "a")
	plan1(t, tm, brief("queued"), brief("done"))
	find(tm, "done").State = StateReported
	cmd := msg(Main, KindMessage, "hi")
	refuse(t, ErrForbidden, tm, User, OpSend, cmd)
	refuse(t, ErrForbidden, tm, "ghost", OpSend, cmd)
	refuse(t, ErrForbidden, tm, "", OpSend, cmd)
	refuse(t, ErrForbidden, tm, "track", OpSend, cmd)
	refuse(t, ErrState, tm, "queued", OpSend, cmd)
	refuse(t, ErrState, tm, "done", OpSend, cmd)
	for _, st := range []string{StateAccepted, StateFailed, StateCancelled} {
		find(tm, "done").State = st
		refuse(t, ErrState, tm, "done", OpSend, cmd)
	}
	ok(t, tm, "a", OpSend, cmd)
}

func TestSendRecipientRules(t *testing.T) {
	tm := running(t, "a")
	plan1(t, tm, brief("queued"), brief("done"))
	find(tm, "done").State = StateAccepted
	refuse(t, ErrInvalid, tm, "a", OpSend, msg("ghost", KindMessage, "x"))
	refuse(t, ErrInvalid, tm, "a", OpSend, msg("", KindMessage, "x"))
	refuse(t, ErrInvalid, tm, "a", OpSend, msg("a", KindMessage, "x"))
	refuse(t, ErrInvalid, tm, Main, OpSend, msg(Main, KindMessage, "x"))
	refuse(t, ErrState, tm, "a", OpSend, msg("queued", KindMessage, "x"))
	refuse(t, ErrState, tm, Main, OpSend, msg("done", KindMessage, "x"))
	for _, k := range []string{KindMessage, KindQuestion} {
		refuse(t, ErrForbidden, tm, Main, OpSend, msg(User, k, "x"))
		refuse(t, ErrForbidden, tm, "a", OpSend, msg(User, k, "x"))
	}
}

func TestSendFieldRules(t *testing.T) {
	tm := running(t, "a")
	for _, k := range []string{"", "Message", "reply", "report", "decision "} {
		refuse(t, ErrInvalid, tm, Main, OpSend, msg("a", k, "x"))
	}
	for _, k := range []string{KindMessage, KindQuestion} {
		reply := msg("a", k, "x")
		reply.ReplyTo = 1
		refuse(t, ErrInvalid, tm, Main, OpSend, reply)
		opts := msg("a", k, "x")
		opts.Options = []string{"x", "y"}
		refuse(t, ErrInvalid, tm, Main, OpSend, opts)
		for _, text := range []string{"", " \n ", strings.Repeat("x", MaxText+1), "esc \x1b[31m", "nul \x00", "cr \r", "bidi \u202e", "bad \xff"} {
			refuse(t, ErrInvalid, tm, Main, OpSend, msg("a", k, text))
		}
		ok(t, tm, Main, OpSend, msg("a", k, strings.Repeat("é", MaxText/2)))
		ok(t, tm, Main, OpSend, msg("a", k, "tabs\tand\nnewlines are fine"))
	}
}

func TestAnswerRules(t *testing.T) {
	tm := running(t, "a", "b")
	ok(t, tm, "a", OpSend, msg(Main, KindQuestion, "q1"))
	ok(t, tm, "a", OpSend, msg("b", KindQuestion, "q2"))
	ok(t, tm, Main, OpSend, msg("a", KindMessage, "m3"))
	reply := func(to string, n int) protocol.TeamCommand {
		return protocol.TeamCommand{To: to, Kind: KindAnswer, Text: "ans", ReplyTo: n}
	}

	refuse(t, ErrInvalid, tm, Main, OpSend, reply("a", 0))
	refuse(t, ErrInvalid, tm, Main, OpSend, reply("a", -1))
	refuse(t, ErrInvalid, tm, Main, OpSend, reply("a", 4))
	refuse(t, ErrInvalid, tm, Main, OpSend, reply("a", 3))
	refuse(t, ErrForbidden, tm, "b", OpSend, reply("a", 1))
	refuse(t, ErrForbidden, tm, Main, OpSend, reply("a", 2))
	refuse(t, ErrForbidden, tm, "a", OpSend, reply("b", 2))
	refuse(t, ErrForbidden, tm, Main, OpSend, reply("b", 1))
	ok(t, tm, Main, OpSend, reply("a", 1))
	refuse(t, ErrState, tm, Main, OpSend, reply("a", 1))
	ok(t, tm, "b", OpSend, reply("a", 2))
	refuse(t, ErrState, tm, "b", OpSend, reply("a", 2))
	refuse(t, ErrInvalid, tm, "b", OpSend, protocol.TeamCommand{To: "a", Kind: KindAnswer, Text: "x"})
}

func TestAnswerNeedsLiveAsker(t *testing.T) {
	tm := running(t, "a")
	ok(t, tm, "a", OpSend, msg(Main, KindQuestion, "q"))
	ok(t, tm, Main, OpCancel, protocol.TeamCommand{Assignment: "a"})
	refuse(t, ErrState, tm, Main, OpSend, protocol.TeamCommand{To: "a", Kind: KindAnswer, Text: "late", ReplyTo: 1})
}

func TestDecisionFlow(t *testing.T) {
	tm := running(t, "a")
	ask := protocol.TeamCommand{To: User, Kind: KindDecision, Text: "ship it?", Options: []string{"ship", "wait"}}
	refuse(t, ErrForbidden, tm, "a", OpSend, ask)
	refuse(t, ErrForbidden, tm, User, OpSend, ask)
	wrongTo := ask
	wrongTo.To = "a"
	refuse(t, ErrInvalid, tm, Main, OpSend, wrongTo)
	wrongTo.To = Main
	refuse(t, ErrInvalid, tm, Main, OpSend, wrongTo)
	withReply := ask
	withReply.ReplyTo = 1
	refuse(t, ErrInvalid, tm, Main, OpSend, withReply)

	ok(t, tm, Main, OpSend, ask)
	ask.Options[0] = "mutated"
	if got := Pending(tm); len(got) != 1 || got[0].Number != 1 || got[0].Options[0] != "ship" {
		t.Fatalf("pending %+v", got)
	}
	Pending(tm)[0].Options[1] = "tampered"
	if tm.Messages[0].Options[1] != "wait" {
		t.Fatal("Pending returned a view into the team")
	}

	answer := func(text string, n int) protocol.TeamCommand { return protocol.TeamCommand{Text: text, ReplyTo: n} }
	for _, sender := range []string{Main, "a", "ghost", ""} {
		refuse(t, ErrForbidden, tm, sender, OpAnswer, answer("ship", 1))
	}
	for _, text := range []string{"", "Ship", "ship ", " ship", "shi", "ship\n", "maybe"} {
		refuse(t, ErrInvalid, tm, User, OpAnswer, answer(text, 1))
	}
	refuse(t, ErrInvalid, tm, User, OpAnswer, answer("ship", 0))
	refuse(t, ErrInvalid, tm, User, OpAnswer, answer("ship", 2))
	refuse(t, ErrInvalid, tm, User, OpAnswer, protocol.TeamCommand{Text: "ship", ReplyTo: 1, Assignment: "a"})
	refuse(t, ErrInvalid, tm, User, OpAnswer, protocol.TeamCommand{Text: "ship", ReplyTo: 1, To: "a"})
	refuse(t, ErrInvalid, tm, User, OpAnswer, protocol.TeamCommand{Text: "ship", ReplyTo: 1, Kind: KindMessage})
	ok(t, tm, User, OpAnswer, answer("wait", 1))
	refuse(t, ErrState, tm, User, OpAnswer, answer("wait", 1))
	refuse(t, ErrState, tm, User, OpAnswer, answer("ship", 1))
	if len(Pending(tm)) != 0 {
		t.Fatal("answered decision is still pending")
	}
	last := tm.Messages[len(tm.Messages)-1]
	if last.From != User || last.To != Main || last.Kind != KindAnswer || last.Text != "wait" || last.ReplyTo != 1 || last.Number != 2 {
		t.Fatalf("bad answer event %+v", last)
	}
}

func TestAnswerOnlyAnswersDecisions(t *testing.T) {
	tm := running(t, "a")
	ok(t, tm, "a", OpSend, msg(Main, KindQuestion, "q"))
	ok(t, tm, Main, OpSend, msg("a", KindMessage, "m"))
	refuse(t, ErrInvalid, tm, User, OpAnswer, protocol.TeamCommand{Text: "q", ReplyTo: 1})
	refuse(t, ErrInvalid, tm, User, OpAnswer, protocol.TeamCommand{Text: "m", ReplyTo: 2})
	if len(Pending(tm)) != 0 {
		t.Fatal("a question is not a human decision")
	}
}

func TestDecisionOptions(t *testing.T) {
	tm := running(t, "a")
	many := []string{"1", "2", "3", "4", "5", "6"}
	bad := map[string][]string{
		"none":       nil,
		"one":        {"x"},
		"seven":      append(append([]string{}, many...), "7"),
		"duplicate":  {"x", "y", "x"},
		"blank":      {"x", " "},
		"empty":      {"x", ""},
		"padded":     {"x", "y "},
		"leading":    {"x", " y"},
		"multi-line": {"x", "y\nz"},
		"tab":        {"x", "y\tz"},
		"too long":   {"x", strings.Repeat("y", MaxOption+1)},
		"unsafe":     {"x", "y\x1b"},
		"bidi":       {"x", "y\u202e"},
	}
	for name, opts := range bad {
		t.Run(name, func(t *testing.T) {
			refuse(t, ErrInvalid, tm, Main, OpSend, protocol.TeamCommand{To: User, Kind: KindDecision, Text: "pick", Options: opts})
		})
	}
	ok(t, tm, Main, OpSend, protocol.TeamCommand{To: User, Kind: KindDecision, Text: "pick", Options: many})
	ok(t, tm, Main, OpSend, protocol.TeamCommand{To: User, Kind: KindDecision, Text: "pick", Options: []string{strings.Repeat("y", MaxOption), "Y"}})
	refuse(t, ErrInvalid, tm, Main, OpSend, protocol.TeamCommand{To: User, Kind: KindDecision, Text: " ", Options: []string{"x", "y"}})
}

func TestPendingListsOnlyUnansweredDecisionsInOrder(t *testing.T) {
	tm := running(t, "a")
	for _, q := range []string{"one", "two", "three"} {
		ok(t, tm, Main, OpSend, protocol.TeamCommand{To: User, Kind: KindDecision, Text: q, Options: []string{"y", "n"}})
	}
	ok(t, tm, "a", OpSend, msg(Main, KindQuestion, "not human"))
	ok(t, tm, User, OpAnswer, protocol.TeamCommand{Text: "y", ReplyTo: 2})
	got := Pending(tm)
	if len(got) != 2 || got[0].Text != "one" || got[1].Text != "three" {
		t.Fatalf("pending %+v", got)
	}
	if got := Pending(nil); got == nil || len(got) != 0 {
		t.Fatalf("nil team: %v", got)
	}
}

func TestRelayKeepsRoomForAnswers(t *testing.T) {
	tm := running(t, "a")
	ok(t, tm, "a", OpSend, msg(Main, KindQuestion, "q"))
	ok(t, tm, Main, OpSend, protocol.TeamCommand{To: User, Kind: KindDecision, Text: "d", Options: []string{"y", "n"}})
	for len(tm.Messages) < MaxMessages-2 {
		ok(t, tm, Main, OpSend, msg("a", KindMessage, "filler"))
	}
	refuse(t, ErrCapacity, tm, Main, OpSend, msg("a", KindMessage, "one too many"))
	refuse(t, ErrCapacity, tm, Main, OpSend, msg("a", KindQuestion, "one too many"))
	refuse(t, ErrCapacity, tm, Main, OpSend, protocol.TeamCommand{To: User, Kind: KindDecision, Text: "d", Options: []string{"y", "n"}})
	ok(t, tm, User, OpAnswer, protocol.TeamCommand{Text: "y", ReplyTo: 2})
	ok(t, tm, Main, OpSend, protocol.TeamCommand{To: "a", Kind: KindAnswer, Text: "a", ReplyTo: 1})
	if len(tm.Messages) != MaxMessages {
		t.Fatalf("%d events", len(tm.Messages))
	}
	refuse(t, ErrCapacity, tm, Main, OpSend, msg("a", KindMessage, "full"))
}

func TestQuestionNeedsRoomForItsOwnAnswer(t *testing.T) {
	tm := running(t, "a")
	for len(tm.Messages) < MaxMessages-2 {
		ok(t, tm, Main, OpSend, msg("a", KindMessage, "filler"))
	}
	ok(t, tm, "a", OpSend, msg(Main, KindQuestion, "last question"))
	refuse(t, ErrCapacity, tm, "a", OpSend, msg(Main, KindMessage, "no room"))
	ok(t, tm, Main, OpSend, protocol.TeamCommand{To: "a", Kind: KindAnswer, Text: "a", ReplyTo: len(tm.Messages)})
}

func TestAbandonedQuestionsStopReservingRoomAndBlocking(t *testing.T) {
	for _, end := range []string{StateCancelled, StateFailed} {
		t.Run(end, func(t *testing.T) {
			tm := running(t, "a", "b")
			ok(t, tm, "b", OpSend, msg("a", KindQuestion, "need your answer"))
			ok(t, tm, Main, OpSend, msg("a", KindQuestion, "status?"))
			refuse(t, ErrState, tm, "b", OpReport, reportCmd("b1"))
			if end == StateCancelled {
				ok(t, tm, Main, OpCancel, protocol.TeamCommand{Assignment: "a"})
			} else {
				find(tm, "a").State = StateFailed
			}
			if len(openEvents(tm)) != 0 {
				t.Fatalf("abandoned questions still open: %+v", openEvents(tm))
			}
			ok(t, tm, "b", OpReport, reportCmd("b1"))
			refuse(t, ErrState, tm, "b", OpSend, msg("a", KindMessage, "x"))
		})
	}
}
