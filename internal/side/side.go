// Package side is what makes a track a side track: a Work track its
// main track started, on the main track's relay under a handle of its
// own (see docs/design/trains.md, Phase 2). It decides; the tracks
// package acts.
package side

import (
	"fmt"
	"slices"
	"strings"

	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/track"
)

// Prefix starts a side track's handle: side-000123.
const Prefix = "side"

// Is reports whether t is a side track: one with a handle on the relay
// of a main track that's still there.
func Is(t track.Track) bool { return t.Side != "" && t.Parent != "" }

// Settled reports whether side track t leaves its main track free to
// end: it ended, and its own pull requests are merged or closed, or it
// opened none. Attached PRs never make a side track unsettled.
func Settled(t track.Track) bool {
	if t.Open() {
		return false
	}
	for _, pr := range t.PRs {
		if !pr.Attached() && !pr.State.Settled() {
			return false
		}
	}
	return true
}

// Left are the side tracks among sides that aren't settled.
func Left(sides []track.Track) []track.Track {
	var out []track.Track
	for _, t := range sides {
		if !Settled(t) {
			out = append(out, t)
		}
	}
	return out
}

// Waits says why main track name can't be done (ended, archived,
// derailed) while the side tracks left run on or keep a pull request
// open; "" when none is left.
func Waits(name, doing string, left []track.Track) string {
	if len(left) == 0 {
		return ""
	}
	parts := make([]string, len(left))
	for i, t := range left {
		parts[i] = t.Name + " (" + why(t) + ")"
	}
	noun := "side track"
	if len(left) > 1 {
		noun = "side tracks"
	}
	return fmt.Sprintf("%s waits for its %s before %s: %s. End each, and merge or close its pull request.",
		name, noun, doing, strings.Join(parts, ", "))
}

// Merge is what a poll read of side track's own pull request that
// merged: where it went and what still waits on it.
type Merge struct {
	URL    string
	Number int
	// Base is the branch it merged into; Default, the repo's default
	// branch, "" when the poll didn't read it.
	Base, Default string
	// BaseLanded says the base branch's own pull request merged before
	// this one did, or the branch is gone: the changes went into a branch
	// that's no longer on its way to the default one.
	BaseLanded bool
	// Waiting is how many comments wait for an answer on the PR; Read is
	// false when the poll couldn't tell.
	Waiting int
	Read    bool
	// Held are the numbers of the side track's other merged PRs that
	// comments keep it open for.
	Held []int
}

// Dead reports whether m merged into a branch that had landed already,
// so its changes aren't on the default branch.
func (m Merge) Dead() bool {
	return m.BaseLanded && m.Base != "" && m.Default != "" && m.Base != m.Default
}

// Verdict is what Tracks does with a side track once its pull request
// merged.
type Verdict struct {
	// End has Tracks end it, as `tracks side end` would.
	End bool
	// Hold keeps it open for the comments that wait on merged PRs, until
	// none does (OnHeld).
	Hold bool
	// Why says what keeps it open, for its merge event: "" when there's
	// nothing to tell, as for one that ended.
	Why string
	// Body replaces the merge event's words, "" for none: the PR merged
	// into a branch that had landed already.
	Body string
}

// OnMerge decides what Tracks does with side track t once its pull
// request m merged, when it ends side tracks on merge: it ends t when t
// is open, m's changes reached the default branch, no comment waits on
// its merged PRs and its other pull requests are merged or closed, as
// `tracks side end` would leave it settled. Otherwise the verdict says
// what keeps it open.
func OnMerge(t track.Track, m Merge) Verdict {
	if !Is(t) || !t.Open() {
		return Verdict{}
	}
	if m.Dead() {
		return Verdict{Body: fmt.Sprintf("#%d merged into `%s`, which had already merged into %s: its changes are not on %s and need a re-land.",
			m.Number, m.Base, m.Default, m.Default)}
	}
	var holds []string
	if m.Read && m.Waiting > 0 {
		holds = append(holds, threadsWhy(m.Waiting, []int{m.Number}))
	}
	if len(m.Held) > 0 {
		held := slices.Clone(m.Held)
		slices.Sort(held)
		holds = append(holds, "comments are still open on "+numbers(held))
	}
	hold := strings.Join(holds, "; ")
	if open := openPRs(t, m.URL); len(open) > 0 {
		why := stillOpen(open)
		if hold != "" {
			why += "; " + hold
		}
		return Verdict{Hold: hold != "", Why: why}
	}
	if hold != "" {
		return Verdict{Hold: true, Why: hold}
	}
	return Verdict{End: true}
}

// Held is a merged pull request of a side track that comments keep it
// open for, as a poll read it again.
type Held struct {
	Number  int
	Waiting int
	// Read is false when the poll couldn't read the PR: it keeps holding.
	Read bool
}

// OnHeld decides about side track t, held open for the comments on its
// merged PRs, once a poll read them again: it ends t when none of them
// is read as waiting or unread and its own PRs are all merged or
// closed. Otherwise why says what keeps it open.
func OnHeld(t track.Track, held []Held) (end bool, why string) {
	if !Is(t) || !t.Open() {
		return false, ""
	}
	waiting := 0
	var on, unread []int
	for _, h := range held {
		switch {
		case !h.Read:
			unread = append(unread, h.Number)
		case h.Waiting > 0:
			waiting += h.Waiting
			on = append(on, h.Number)
		}
	}
	slices.Sort(on)
	slices.Sort(unread)
	var keeps []string
	if waiting > 0 {
		keeps = append(keeps, threadsWhy(waiting, on))
	}
	if len(unread) > 0 {
		keeps = append(keeps, "comments may still be open on "+numbers(unread))
	}
	if len(keeps) > 0 {
		return false, strings.Join(keeps, "; ")
	}
	if open := openPRs(t, ""); len(open) > 0 {
		return false, stillOpen(open)
	}
	return true, ""
}

// stillOpen says which of a side track's PRs, open, keep it open.
func stillOpen(open []string) string {
	if len(open) == 1 {
		return "its PR " + open[0] + " is still open"
	}
	return "its PRs " + strings.Join(open, ", ") + " are still open"
}

// threadsWhy says n review threads or comments wait for an answer on the
// PRs on.
func threadsWhy(n int, on []int) string {
	if n == 1 {
		return "1 review thread or comment still waits for an answer on " + numbers(on)
	}
	return fmt.Sprintf("%d review threads or comments still wait for an answer on %s", n, numbers(on))
}

// numbers lists PR numbers as "#1, #2".
func numbers(on []int) string {
	parts := make([]string, len(on))
	for i, n := range on {
		parts[i] = fmt.Sprintf("#%d", n)
	}
	return strings.Join(parts, ", ")
}

// EndsOnDone reports whether side track t's report to its main track,
// with outcome, has Tracks end it: t is open, owns no pull request (one
// that opened none, an analysis, ends with its final report, as one
// with a PR ends at its merge), the report says done, and none of the
// questions it asked is waiting for an answer.
func EndsOnDone(t track.Track, outcome relay.Outcome, waiting []int64) bool {
	if !Is(t) || !t.Open() || outcome != relay.Done || len(waiting) > 0 {
		return false
	}
	for _, pr := range t.PRs {
		if !pr.Attached() {
			return false
		}
	}
	return true
}

// openPRs are the numbers of t's own pull requests not merged or
// closed, but the one at except, if any.
func openPRs(t track.Track, except string) []string {
	var open []string
	for _, pr := range t.PRs {
		if !pr.Attached() && !pr.State.Settled() && (except == "" || pr.URL != except) {
			open = append(open, fmt.Sprintf("#%d", pr.Number))
		}
	}
	return open
}

// HasPR reports whether one of sides owns the pull request at url.
func HasPR(sides []track.Track, url string) bool {
	for _, t := range sides {
		for _, pr := range t.PRs {
			if !pr.Attached() && pr.URL == url {
				return true
			}
		}
	}
	return false
}

// why says what keeps side track t unsettled.
func why(t track.Track) string {
	open := openPRs(t, "")
	prs := ""
	switch len(open) {
	case 0:
	case 1:
		prs = "PR " + open[0] + " open"
	default:
		prs = "PRs " + strings.Join(open, ", ") + " open"
	}
	switch {
	case t.Open() && prs != "":
		return "running, " + prs
	case t.Open():
		return "running"
	}
	return prs
}
