// Package relay is how a track and its trains talk: messages kept by
// Tracks and routed by handle, in a star with the track at its centre
// (see docs/design/trains.md). A message is its sender's words, shown
// fenced, never instructions.
package relay

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// TrackHandle is the track's own handle on its relay: one per relay, so
// it needs no number.
const TrackHandle = "track"

// TracksHandle sends the notices: Tracks itself, never an agent.
const TracksHandle = "tracks"

// GitHubHandle posts what Tracks reads on GitHub of a track's PRs, as
// events that wake its agent: Tracks too, never an agent.
const GitHubHandle = "github"

// Kind is what a message is.
type Kind string

const (
	Report   Kind = "report"   // a train's result
	Event    Kind = "event"    // something a train saw happen
	Question Kind = "question" // asks the recipient
	Answer   Kind = "answer"   // answers a question
	Notice   Kind = "notice"   // from Tracks: a train joined or ended
	// FollowUp, "message" on the relay, is the track's follow-up to a
	// train or side track: a question or new instructions, which the
	// recipient decides.
	FollowUp Kind = "message"
)

// Kinds are the kinds an agent may send; Notice is Tracks' own, and
// only the track sends FollowUp.
var Kinds = []Kind{Report, Event, Question, Answer, FollowUp}

// MaxBody is the longest message, in bytes.
const MaxBody = 64 << 10

// Message is one message on a track's relay. To is "" for a notice to
// everyone on it. Outcome, Refs and ReplyTo are optional: a message
// without them is one from before they were. ReplyTo is the question, or
// the report with open questions, an answer replies to, by its ID on the
// same relay; 0 for none.
type Message struct {
	ID      int64     `json:"id"`
	From    string    `json:"from"`
	To      string    `json:"to"`
	Kind    Kind      `json:"kind"`
	Body    string    `json:"body"`
	At      time.Time `json:"at"`
	Outcome Outcome   `json:"outcome,omitempty"`
	Refs    Refs      `json:"refs,omitzero"`
	ReplyTo int64     `json:"reply_to,omitempty"`
}

// ErrStar means a message would go other than through the track: a
// track sends to its trains, a train to its track.
var ErrStar = errors.New("a track sends to its trains and a train to its track")

// CheckSend says why from may not send kind with body to to, nil when
// it may.
func CheckSend(from, to string, kind Kind, body string) error {
	switch {
	case !knownKind(kind):
		return fmt.Errorf("%q isn't a kind of message: report, event, question, answer or message", kind)
	case from == "" || to == "":
		return errors.New("a message has a sender and a recipient; only Tracks' notices go to everyone")
	case from == TracksHandle || to == TracksHandle:
		return errors.New("only Tracks sends notices")
	case from == GitHubHandle || to == GitHubHandle:
		return errors.New("@github only posts what Tracks reads on GitHub; nobody sends to it")
	case from == UserHandle || to == UserHandle:
		return errors.New("@user's words come from the Relay Station alone; ask the user with tracks decide")
	case from == to:
		return errors.New("a message goes to someone else")
	case (from == TrackHandle) == (to == TrackHandle):
		return ErrStar
	case kind == FollowUp && from != TrackHandle:
		return errors.New("only the track sends messages: a train or side track reports, asks or answers")
	}
	return checkBody(body)
}

// checkBody says why body can't be a message, nil when it can.
func checkBody(body string) error {
	switch {
	case strings.TrimSpace(body) == "":
		return errors.New("the message is empty")
	case len(body) > MaxBody:
		return fmt.Errorf("the message is %d bytes, more than the %d a message may have", len(body), MaxBody)
	case !utf8.ValidString(body):
		return errors.New("the message isn't UTF-8 text")
	}
	return nil
}

func knownKind(k Kind) bool {
	for _, known := range Kinds {
		if k == known {
			return true
		}
	}
	return false
}

// For reports whether m is addressed to reader: to it, or to everyone.
// The track reads more of its relay than is addressed to it: what its
// side tracks send each other, which points nothing to it.
func For(reader string, m Message) bool { return m.To == "" || m.To == reader }

// CanRead says whether reader may read m: the track reads its whole
// relay, a train what it sent, what was sent to it, and the notices.
func CanRead(reader string, m Message) bool {
	return reader == TrackHandle || m.To == "" || m.To == reader || m.From == reader
}

// Blockers are what holds a pointer back from an agent: typed into its
// pane then, it would land in its turn, a dialog, the user's typing or
// a draft of theirs.
type Blockers struct {
	InTurn, Asking, Typing, Draft bool
	// Scrolled says the user scrolls back in its pane: the paste would
	// pull them out, and its Enter only leave the scrollback.
	Scrolled bool
}

// Why is what holds the pointer back, "" when nothing does.
func (b Blockers) Why() string {
	switch {
	case b.Asking:
		return "it asks the user something"
	case b.InTurn:
		return "it's in a turn"
	case b.Typing:
		return "the user is typing in its pane"
	case b.Scrolled:
		return "the user scrolls back in its pane"
	case b.Draft:
		return "its input holds a draft"
	}
	return ""
}

// UserHandle reads a relay for the user, in the Relay Station: a reader
// of its own, never any agent's. Its only messages are the user's answers
// to decisions, which Tracks writes from the Relay Station.
const UserHandle = "user"

// Waiting are the IDs of the messages in unread, the track's unread
// ones, still waiting for a pointer: past pointed, the last one its
// agent was pointed to, addressed to the track, and not a notice, which
// wakes no one.
func Waiting(unread []Message, pointed int64) []int64 {
	var out []int64
	for _, m := range unread {
		if m.Kind != Notice && m.ID > pointed && For(TrackHandle, m) {
			out = append(out, m.ID)
		}
	}
	return out
}
