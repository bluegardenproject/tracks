package track

import (
	"fmt"
	"regexp"
	"strconv"
	"time"
)

// PR is one of a track's pull requests.
type PR struct {
	URL       string // https://github.com/<owner>/<name>/pull/<number>
	Repo      string // <owner>/<name>
	Number    int
	State     PRState
	Role      PRRole    // own (default / "") or attached
	CheckedAt time.Time // zero until the poll asked GitHub
	// Health is what GitHub answered of its conflicts and checks, on
	// a PR the poll read from it; zero on one read from the store.
	Health Health
}

// PRRole is whether a track owns a pull request or only watches it.
type PRRole string

const (
	PROwn      PRRole = "own"
	PRAttached PRRole = "attached"
)

// Attached reports whether p is watched rather than opened by the track.
func (p PR) Attached() bool { return p.Role == PRAttached }

// Own reports whether p belongs to the track (default when Role is empty).
func (p PR) Own() bool { return !p.Attached() }

// PRState is where a pull request is.
type PRState string

const (
	PROpen   PRState = "open"
	PRDraft  PRState = "draft"
	PRMerged PRState = "merged"
	PRClosed PRState = "closed"
)

// Settled reports whether s can't change on its own any more, so the
// poll stops asking.
func (s PRState) Settled() bool { return s == PRMerged || s == PRClosed }

// prURL is a GitHub pull request link, with or without a trailing
// /files, #anchor or query.
var prURL = regexp.MustCompile(`^https://github\.com/([\w.-]+)/([\w.-]+)/pull/(\d+)(?:[/?#]\S*)?$`)

// ParsePR reads a pull request link into an open PR, its URL in one
// form so the same PR is found again.
func ParsePR(url string) (PR, bool) {
	m := prURL.FindStringSubmatch(url)
	if m == nil {
		return PR{}, false
	}
	n, err := strconv.Atoi(m[3])
	if err != nil || n <= 0 {
		return PR{}, false
	}
	repo := m[1] + "/" + m[2]
	return PR{URL: "https://github.com/" + repo + "/pull/" + m[3], Repo: repo, Number: n, State: PROpen}, true
}

// The PR statuses, from a track's PRs; PRStatus words the label for
// how many there are.
var (
	NoPRs     = Status{ID: "none"}
	PRsOpen   = Status{ID: "open", Label: "PR open", Badge: BadgeInfo, Priority: 1}
	PRsMerged = Status{ID: "merged", Label: "PR merged", Badge: BadgeInfo, Priority: 2}
	PRsClosed = Status{ID: "closed", Label: "PR closed", Badge: BadgeInfo, Priority: 3}
)

// PRStatuses are every PR status shown, by priority.
var PRStatuses = []Status{PRsOpen, PRsMerged, PRsClosed}

// PRStatusByID is the PR status whose ID is id, none for one it doesn't
// know; its label is the one for a single PR.
func PRStatusByID(id string) Status { return byID(PRStatuses, id) }

// PRStatus is the PR status prs give: open while an own PR is (a draft
// counts), else merged when one was, else closed. Attached PRs don't
// affect a track's PR status.
func PRStatus(prs []PR) Status {
	var open, merged, own int
	for _, p := range prs {
		if p.Attached() {
			continue
		}
		own++
		switch p.State {
		case PROpen, PRDraft:
			open++
		case PRMerged:
			merged++
		}
	}
	s := NoPRs
	switch {
	case open > 1:
		s = PRsOpen
		s.Label = fmt.Sprintf("%d PRs open", open)
	case open == 1:
		s = PRsOpen
	case merged > 1:
		s = PRsMerged
		s.Label = "PRs merged"
	case merged == 1:
		s = PRsMerged
	case own > 1:
		s = PRsClosed
		s.Label = "PRs closed"
	case own == 1:
		s = PRsClosed
	}
	return s
}
