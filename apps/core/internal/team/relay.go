package team

import (
	"slices"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

// openEvents lists the questions and decisions still waiting for an answer.
// A question whose asker or addressee is no longer running is abandoned: it
// stops waiting, stops reserving room and stops blocking reports.
func openEvents(t *protocol.Team) []protocol.RelayEvent {
	var out []protocol.RelayEvent
	for _, m := range t.Messages {
		if (m.Kind == KindQuestion || m.Kind == KindDecision) &&
			!answered(t, m.Number) && live(t, m.From) && live(t, m.To) {
			out = append(out, m)
		}
	}
	return out
}

func answered(t *protocol.Team, number int) bool {
	return slices.ContainsFunc(t.Messages, func(m protocol.RelayEvent) bool {
		return m.Kind == KindAnswer && m.ReplyTo == number
	})
}

// openFor returns an open question that involves the assignment.
func openFor(t *protocol.Team, id string) (protocol.RelayEvent, bool) {
	for _, m := range openEvents(t) {
		if m.Kind == KindQuestion && (m.From == id || m.To == id) {
			return m, true
		}
	}
	return protocol.RelayEvent{}, false
}

// room checks that one more event fits while every open question or decision
// keeps a slot for its answer. A new question or decision reserves its own;
// an answer uses the slot already reserved for it.
func room(t *protocol.Team, kind string) error {
	need := 1
	if kind != KindAnswer {
		need += len(openEvents(t))
	}
	if kind == KindQuestion || kind == KindDecision {
		need++
	}
	if len(t.Messages)+need > MaxMessages {
		return fail(ErrCapacity, "relay holds %d of %d events, the rest are reserved for answers", len(t.Messages), MaxMessages)
	}
	return nil
}

func appendEvent(t *protocol.Team, e protocol.RelayEvent) {
	e.Number = len(t.Messages) + 1
	e.Options = slices.Clone(e.Options)
	t.Messages = append(t.Messages, e)
}

func send(t *protocol.Team, sender string, cmd protocol.TeamCommand) error {
	if err := only(cmd, func(c *protocol.TeamCommand) { c.To, c.Kind, c.Text, c.Options, c.ReplyTo = "", "", "", nil, 0 }); err != nil {
		return err
	}
	switch sender {
	case User:
		return fail(ErrForbidden, "the user answers decisions with %s", OpAnswer)
	case Main:
	default:
		if _, err := runner(t, sender); err != nil {
			return err
		}
	}
	switch cmd.Kind {
	case KindDecision:
		if sender != Main {
			return fail(ErrForbidden, "only main asks the user for a decision")
		}
		if cmd.To != User {
			return fail(ErrInvalid, "a decision goes to %s", User)
		}
		if cmd.ReplyTo != 0 {
			return fail(ErrInvalid, "a decision does not reply")
		}
		if err := options(cmd.Options); err != nil {
			return err
		}
	case KindMessage, KindQuestion, KindAnswer:
		if len(cmd.Options) != 0 {
			return fail(ErrInvalid, "only a decision offers options")
		}
		if err := recipient(t, sender, cmd.To); err != nil {
			return err
		}
		if cmd.Kind == KindAnswer {
			if err := checkReply(t, sender, cmd); err != nil {
				return err
			}
		} else if cmd.ReplyTo != 0 {
			return fail(ErrInvalid, "only an answer replies")
		}
	default:
		return fail(ErrInvalid, "unknown kind %s", quote(cmd.Kind))
	}
	if err := text("text", cmd.Text, MaxText); err != nil {
		return err
	}
	if err := room(t, cmd.Kind); err != nil {
		return err
	}
	appendEvent(t, protocol.RelayEvent{From: sender, To: cmd.To, Kind: cmd.Kind, Text: cmd.Text, Options: cmd.Options, ReplyTo: cmd.ReplyTo})
	return nil
}

func recipient(t *protocol.Team, sender, to string) error {
	switch {
	case to == User:
		return fail(ErrForbidden, "only a decision reaches the user")
	case to == sender:
		return fail(ErrInvalid, "cannot send to yourself")
	case to == Main:
		return nil
	}
	a := find(t, to)
	if a == nil {
		return fail(ErrInvalid, "unknown recipient %s", quote(to))
	}
	if a.State != StateRunning {
		return fail(ErrState, "recipient %s is %s, not running", a.ID, a.State)
	}
	return nil
}

// checkReply requires the answer to settle exactly one open question that was
// addressed to sender by the recipient.
func checkReply(t *protocol.Team, sender string, cmd protocol.TeamCommand) error {
	n := cmd.ReplyTo
	if n < 1 || n > len(t.Messages) || t.Messages[n-1].Kind != KindQuestion {
		return fail(ErrInvalid, "reply_to %d is not a question", n)
	}
	q := t.Messages[n-1]
	if q.To != sender || q.From != cmd.To {
		return fail(ErrForbidden, "question %d was not addressed to %s by %s", n, sender, quote(cmd.To))
	}
	if answered(t, n) {
		return fail(ErrState, "question %d is already answered", n)
	}
	return nil
}

func answer(t *protocol.Team, sender string, cmd protocol.TeamCommand) error {
	if sender != User {
		return fail(ErrForbidden, "only the user answers a decision")
	}
	err := only(cmd, func(c *protocol.TeamCommand) {
		c.ReplyTo, c.Text = 0, ""
		if c.Kind == KindAnswer {
			c.Kind = ""
		}
		if c.To == Main {
			c.To = ""
		}
	})
	if err != nil {
		return err
	}
	n := cmd.ReplyTo
	if n < 1 || n > len(t.Messages) || t.Messages[n-1].Kind != KindDecision {
		return fail(ErrInvalid, "reply_to %d is not a decision", n)
	}
	if answered(t, n) {
		return fail(ErrState, "decision %d is already answered", n)
	}
	if !slices.Contains(t.Messages[n-1].Options, cmd.Text) {
		return fail(ErrInvalid, "answer must be exactly one of the offered options")
	}
	if err := room(t, KindAnswer); err != nil {
		return err
	}
	appendEvent(t, protocol.RelayEvent{From: User, To: Main, Kind: KindAnswer, Text: cmd.Text, ReplyTo: n})
	return nil
}
