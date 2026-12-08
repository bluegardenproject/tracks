// Package train is the trains a track hands tasks to: their handles,
// their agents and their status (see docs/design/trains.md). The
// reviewer is the first.
package train

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/bluegardenproject/tracks/internal/review"
	"github.com/bluegardenproject/tracks/internal/track"
)

// Agent is the kind of agent a train runs.
type Agent string

// Reviewer reviews a track's changes.
const Reviewer Agent = "reviewer"

// ReadsRelay says whether a's train reads its relay messages itself.
// The reviewer runs no commands, so it doesn't: Tracks types questions
// to it (tracks review --ask).
func (a Agent) ReadsRelay() bool { return false }

// Prefix starts the handles of a's trains: its name, until Settings
// sets one.
func (a Agent) Prefix() string { return string(a) }

// Name is how a is shown.
func (a Agent) Name() string {
	if a == "" {
		return ""
	}
	if strings.Contains(string(a), "/") {
		return string(a)
	}
	return strings.ToUpper(string(a[:1])) + string(a[1:])
}

// ReviewerHandle is the handle of a review started before reviews had
// handles of their own; a new review's is its prefix and a number.
const ReviewerHandle = "reviewer"

var handlePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// CheckHandle says why h can't be a train's handle, nil when it can:
// a lower-case letter, then up to 31 lower-case letters, digits and
// hyphens.
func CheckHandle(h string) error {
	if !handlePattern.MatchString(h) {
		return fmt.Errorf("%q isn't a train's name: a lower-case letter, then up to 31 lower-case letters, digits and hyphens", h)
	}
	return nil
}

// Train is one of a track's trains.
type Train struct {
	Track, Handle string
	Agent         Agent
	// Engine is the agent CLI and model it runs on, for people.
	Engine string
	// Target is the checkout a reviewer reviews, "" for another train.
	Target string
	// Status is a Station status; Outcome a second badge, such as a
	// review's, or none.
	Status, Outcome track.Status
	// Held says a message of its waits for the track's pointer, held
	// back: the Platform offers Collect messages under it.
	Held bool
	// Asking says a question to it waits for its answer.
	Asking bool
	// ReadsRelay says this train reads relay messages addressed to it.
	ReadsRelay bool
	// Plugin is the display name of the plugin it came from when it
	// started, and Title what its track called it; "" for none. The
	// reviewer and a train from before titles have neither.
	Plugin, Title string
}

// Label is how people see tr: [plugin] title, with its handle for a
// title it hasn't; its handle alone without a plugin.
func (tr Train) Label() string { return Label(tr.Plugin, tr.Title, tr.Handle) }

// Label is how people see a train with handle, from plugin's display
// name and title: "[plugin] title", "[plugin] handle" without a title,
// and handle alone without a plugin. Relay messages show the handle.
func Label(plugin, title, handle string) string {
	if plugin == "" {
		return handle
	}
	if title == "" {
		title = handle
	}
	return "[" + plugin + "] " + title
}

// PRsSettled reports whether prs are all merged or closed, with at
// least one pull request.
func PRsSettled(prs []track.PR) bool {
	if len(prs) == 0 {
		return false
	}
	for _, pr := range prs {
		if !pr.State.Settled() {
			return false
		}
	}
	return true
}

// EndOnSettled reports whether train tr's work is over once its track's
// pull requests are prs: all of them are merged or closed (at least
// one), no question to tr waits for its answer, and it holds no
// messages for Collect messages.
func EndOnSettled(tr Train, prs []track.PR) bool {
	if tr.Asking || tr.Held {
		return false
	}
	return PRsSettled(prs)
}

// A review's outcome, a second badge beside the reviewer's status.
var (
	Pass    = track.Status{ID: "pass", Label: "pass", Badge: track.BadgeInfo}
	Blocked = track.Status{ID: "blocked", Label: "blocked", Badge: track.BadgeDanger}
)

// ReviewerFacts are what a reviewer's status is read from.
type ReviewerFacts struct {
	// Pane says the reviewer's pane is open: it stays after its agent
	// exits, until the reviewer is ended.
	Pane bool
	// Exited says its agent exited, its pane left.
	Exited bool
	// Report is its report, "" before it's in.
	Report string
	// AsksTrust says its screen asks whether to trust the worktree.
	AsksTrust bool
	// AsksApproval says its screen asks whether to approve MCP servers,
	// which Tracks declined and the screen still shows: it waits for
	// someone, whatever its report says.
	AsksApproval bool
	// Asking says a question to it waits for its answer.
	Asking bool
}

// ReviewerStatus is the status and outcome of a reviewer with facts f;
// ok is false when there's no reviewer. Without its pane there's none:
// what's left of a run doesn't say whether it ended or never started.
// One that exited without a report, or while asked a question, is
// agent exited.
func ReviewerStatus(f ReviewerFacts) (status, outcome track.Status, ok bool) {
	if !f.Pane {
		return track.Status{}, track.Status{}, false
	}
	outcome = OutcomeOf(f.Report)
	switch {
	case f.Exited && (f.Asking || f.Report == ""):
		return track.Exited, outcome, true
	case f.AsksApproval:
		return track.ActionRequired, outcome, true
	case f.Asking:
		return track.Active, outcome, true
	case notRun(f.Report):
		return track.Error, outcome, true
	case f.Report != "":
		return track.Done, outcome, true
	case f.AsksTrust:
		return track.ActionRequired, outcome, true
	}
	return track.Active, outcome, true
}

// notRun says report is the stand-in of a review that gave none.
func notRun(report string) bool {
	lines := strings.Split(strings.TrimSpace(report), "\n")
	return strings.TrimSpace(lines[len(lines)-1]) == review.Outcome+" "+review.NotRun
}

// OutcomeOf is report's outcome, Pass or Blocked from its last outcome
// line, or none.
func OutcomeOf(report string) track.Status {
	lines := strings.Split(report, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		rest, ok := strings.CutPrefix(strings.TrimSpace(lines[i]), review.Outcome)
		if !ok {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(rest)) {
		case Pass.ID:
			return Pass
		case Blocked.ID:
			return Blocked
		}
		return track.Status{}
	}
	return track.Status{}
}

// StatusOf is the train status or outcome whose ID is id: a Station
// status, or Pass or Blocked; none for an ID it doesn't know.
func StatusOf(id string) track.Status {
	for _, s := range append([]track.Status{Pass, Blocked}, track.Statuses...) {
		if s.ID == id {
			return s
		}
	}
	return track.Status{}
}
