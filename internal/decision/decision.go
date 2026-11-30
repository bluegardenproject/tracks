// Package decision is the decision inbox (docs/design/trains.md, Phase
// 3 step 3): what a track asks the user to decide in the Relay Station,
// who may ask, what an answer is and how its asker hears it. It decides;
// the tracks package stores and acts.
package decision

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/side"
	"github.com/bluegardenproject/tracks/internal/track"
)

// State is where a decision is.
type State string

const (
	Open      State = "open"      // waits for the user
	Answered  State = "answered"  // the user answered it
	Withdrawn State = "withdrawn" // its asker took it back
	Closed    State = "closed"    // its track ended first
)

// Askers: the track's agent, as it's known on its relay, or Tracks.
const (
	AgentAsker  = relay.TrackHandle
	TracksAsker = relay.TracksHandle
)

// Decision is one question to the user.
type Decision struct {
	ID    int64  `json:"id"`
	Track string `json:"track"`
	// Asker is AgentAsker or TracksAsker; Topic names the part of Tracks
	// that asked, "" for an agent.
	Asker    string     `json:"asker"`
	Topic    string     `json:"topic,omitempty"`
	Question string     `json:"question"`
	Body     string     `json:"body,omitempty"`
	Refs     relay.Refs `json:"refs,omitzero"`
	Options  []string   `json:"options,omitempty"`
	State    State      `json:"state"`
	// Answer is the option the user chose, Reply their words; either
	// may be "". Message is the relay message that told the asker.
	Answer  string    `json:"answer,omitempty"`
	Reply   string    `json:"reply,omitempty"`
	Message int64     `json:"message,omitempty"`
	At      time.Time `json:"at"`
	// RemindedAt is when its reminder went, zero before; SettledAt when
	// it stopped being open, zero while it is.
	RemindedAt time.Time `json:"reminded_at,omitzero"`
	SettledAt  time.Time `json:"settled_at,omitzero"`
}

// Request is a decision as its asker gives it: refs not yet resolved.
type Request struct {
	Question string   `json:"question"`
	Body     string   `json:"body,omitempty"`
	Options  []string `json:"options,omitempty"`
	Refs     []string `json:"refs,omitempty"`
}

// The limits on a request, in bytes, and on its options.
const (
	MaxQuestion = 500
	MaxOption   = 60
	MaxOptions  = 6
)

// RemindAfter is how long an open decision waits before its one
// reminder.
const RemindAfter = time.Hour

// CheckAsker says why t's agent may not ask the user, nil when it may:
// a main track or a plain Work track asks; side tracks ask their main
// track, and Review, Ask, Plan and Doc tracks don't ask at all. Trains
// never reach here: they aren't the track's agent.
func CheckAsker(t track.Track) error {
	switch {
	case side.Is(t):
		return errors.New("a side track asks its main track: tracks relay send --to track --kind question")
	case t.Kind != track.Work:
		return fmt.Errorf("a %s track doesn't ask the user through the inbox: ask in the chat", t.Kind)
	case !t.Open():
		return errors.New("the track has ended")
	}
	return nil
}

// Check is r, checked: a question on one line, a body and options
// within their limits, options on one line each, each once. Refs are
// left to relay.Fields.Resolve.
func (r Request) Check() error {
	q := strings.TrimSpace(r.Question)
	switch {
	case q == "":
		return errors.New("a decision has a question")
	case len(q) > MaxQuestion:
		return fmt.Errorf("the question is %d bytes, more than the %d it may have: put the rest in the body", len(q), MaxQuestion)
	case strings.ContainsAny(q, "\r\n"):
		return errors.New("the question is one line: put the rest in the body")
	case !text(q) || !utf8.ValidString(r.Body):
		return errors.New("the question and the body are UTF-8 text")
	case len(r.Body) > relay.MaxBody:
		return fmt.Errorf("the body is %d bytes, more than the %d it may have", len(r.Body), relay.MaxBody)
	case len(r.Options) > MaxOptions:
		return fmt.Errorf("a decision has at most %d options, not %d: the user can always reply in words", MaxOptions, len(r.Options))
	}
	for i, o := range r.Options {
		o = strings.TrimSpace(o)
		switch {
		case o == "":
			return errors.New("an option is empty")
		case len(o) > MaxOption:
			return fmt.Errorf("option %q is longer than %d bytes", o, MaxOption)
		case strings.ContainsAny(o, "\r\n") || !text(o):
			return fmt.Errorf("option %q is one line of text", o)
		case slices.Contains(trimmed(r.Options[:i]), o):
			return fmt.Errorf("option %q is there twice", o)
		}
	}
	return nil
}

// Clean is r as it's kept: its question and options trimmed, its body
// without trailing space.
func (r Request) Clean() Request {
	r.Question = strings.TrimSpace(r.Question)
	r.Body = strings.TrimRight(r.Body, " \t\r\n")
	r.Options = trimmed(r.Options)
	return r
}

func trimmed(options []string) []string {
	out := make([]string, len(options))
	for i, o := range options {
		out[i] = strings.TrimSpace(o)
	}
	return out
}

// text reports whether s is valid UTF-8 without control characters
// other than newlines and tabs.
func text(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	return strings.IndexFunc(s, func(r rune) bool {
		return r < 0x20 && r != '\n' && r != '\t' || r == 0x7f || r >= 0x80 && r <= 0x9f
	}) < 0
}

// Answer is the user's: an option, their words, or both.
type Answer struct {
	Option string `json:"option,omitempty"`
	Reply  string `json:"reply,omitempty"`
}

// CheckAnswer says why a can't answer d, nil when it can.
func CheckAnswer(d Decision, a Answer) error {
	switch {
	case d.State != Open:
		return fmt.Errorf("decision #%d is %s", d.ID, d.State)
	case a.Option == "" && strings.TrimSpace(a.Reply) == "":
		return errors.New("an answer chooses an option or says something")
	case a.Option != "" && !slices.Contains(d.Options, a.Option):
		return fmt.Errorf("%q isn't one of decision #%d's options", a.Option, d.ID)
	case len(a.Reply) > relay.MaxBody:
		return fmt.Errorf("the reply is %d bytes, more than the %d it may have", len(a.Reply), relay.MaxBody)
	case !utf8.ValidString(a.Reply):
		return errors.New("the reply isn't UTF-8 text")
	}
	return nil
}

// CheckWithdraw says why asker may not withdraw d, nil when it may: only
// its asker does, and only while it's open.
func CheckWithdraw(d Decision, asker string) error {
	switch {
	case d.Asker != asker:
		return fmt.Errorf("decision #%d isn't yours to withdraw", d.ID)
	case d.State != Open:
		return fmt.Errorf("decision #%d is already %s", d.ID, d.State)
	}
	return nil
}

// AnswerBody is the relay message that brings a's answer to d to its
// asker: the question it answers, then the user's choice and words.
func AnswerBody(d Decision, a Answer) string {
	lines := []string{fmt.Sprintf("Decision #%d: %s", d.ID, d.Question)}
	if a.Option != "" {
		lines = append(lines, "The user chose: "+a.Option)
	}
	if reply := strings.TrimSpace(a.Reply); reply != "" {
		if a.Option != "" {
			lines = append(lines, "", "And said:")
		} else {
			lines = append(lines, "The user said:")
		}
		lines = append(lines, reply)
	}
	return strings.Join(lines, "\n")
}

// ReminderDue reports whether d's one reminder is due at now: it's still
// open an hour after it opened, and wasn't reminded of yet.
func ReminderDue(d Decision, now time.Time) bool {
	return d.State == Open && d.RemindedAt.IsZero() && !now.Before(d.At.Add(RemindAfter))
}

// Waiting are the open decisions among ds, oldest first.
func Waiting(ds []Decision) []Decision {
	var out []Decision
	for _, d := range ds {
		if d.State == Open {
			out = append(out, d)
		}
	}
	slices.SortFunc(out, func(a, b Decision) int { return a.At.Compare(b.At) })
	return out
}

// Summary lists ds, the decisions waiting for the user, one line each,
// for a main track's agent after a restart; "" for none.
func Summary(ds []Decision) string {
	if len(ds) == 0 {
		return ""
	}
	lines := []string{"Decisions waiting for the user, in the Relay Station:"}
	for _, d := range ds {
		lines = append(lines, fmt.Sprintf("- #%d, asked %s: %s", d.ID, d.At.Local().Format("Jan 2 15:04"), d.Question))
	}
	return strings.Join(lines, "\n")
}

// Opened is what tracks decide prints once d is open.
func Opened(d Decision) string {
	return fmt.Sprintf("Decision #%d is open in the Relay Station. The user's answer comes as a relay message from @user; "+
		"tracks decide --withdraw %d takes it back.", d.ID, d.ID)
}

// Status is a track's open decisions as a badge, as the Station and the
// Platform draw it: none has no label.
func Status(open int) track.Status {
	switch {
	case open <= 0:
		return track.Status{}
	case open == 1:
		return track.Status{ID: "decision", Label: "1 decision", Badge: track.BadgeWarning}
	}
	return track.Status{ID: "decision", Label: fmt.Sprintf("%d decisions", open), Badge: track.BadgeWarning}
}
