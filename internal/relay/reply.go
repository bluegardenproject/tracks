package relay

import (
	"errors"
	"fmt"
)

// ErrNotAnswer means a message other than an answer names a question
// it replies to.
var ErrNotAnswer = errors.New("only an answer replies to a question: send it --kind answer")

// CheckReply says why m, from its sender to its recipient, may not
// reply to q, a message on the same relay; nil when it may. Only an
// answer replies, to a question that asked its sender, or to a report
// sent to it, which holds the questions its author left open; it goes
// back to the one who asked or reported.
func CheckReply(m, q Message) error {
	switch {
	case m.Kind != Answer:
		return ErrNotAnswer
	case q.Kind != Question && q.Kind != Report:
		article := "a"
		if q.Kind == Event || q.Kind == Answer {
			article = "an"
		}
		return fmt.Errorf("#%d is %s %s, not a question or a report", q.ID, article, q.Kind)
	case q.To != m.From:
		return fmt.Errorf("#%d asked @%s, not @%s", q.ID, q.To, m.From)
	case q.From != m.To:
		return fmt.Errorf("#%d is @%s's %s: send the answer to it, --to %s", q.ID, q.From, q.Kind, q.From)
	}
	return nil
}

// Open are the questions in msgs, a relay's messages, that no answer
// among them replies to, oldest first.
func Open(msgs []Message) []Message {
	answered := map[int64]bool{}
	for _, m := range msgs {
		if m.Kind == Answer && m.ReplyTo != 0 {
			answered[m.ReplyTo] = true
		}
	}
	var out []Message
	for _, m := range msgs {
		if m.Kind == Question && !answered[m.ID] {
			out = append(out, m)
		}
	}
	return out
}
