// Package mergeplan is Phase 3 step 4 of docs/design/trains.md: merge
// plans, an ordered list of pull requests a main track proposes for
// Tracks to merge on the user's approval, each PR pinned to its commit.
// It decides; the tracks package stores, polls GitHub and merges.
package mergeplan

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/bluegardenproject/tracks/internal/side"
	"github.com/bluegardenproject/tracks/internal/track"
)

// Topic is the decision topic for merge plan gates and re-approvals.
const Topic = "merge-plan"

// Options offered in a merge plan decision gate.
const (
	ApproveOption = "Approve"
	DenyOption    = "Deny"
)

// State is where a merge plan is.
type State string

const (
	Pending   State = "pending"   // waits for initial user approval
	Approved  State = "approved"  // approved; Tracks drives it on poll ticks
	Paused    State = "paused"    // paused on new commits; waits for re-approval
	Stopped   State = "stopped"   // stopped on a problem; main track fixes and resumes
	Done      State = "done"      // all PRs merged
	Cancelled State = "cancelled" // cancelled by user, denied, cancelled by main track, or track ended
)

// Active reports whether s is still in play (not done or cancelled).
func (s State) Active() bool {
	return s == Pending || s == Approved || s == Paused || s == Stopped
}

// ItemState is where one PR in a merge plan is.
type ItemState string

const (
	ItemWaiting ItemState = "waiting" // waiting its turn, CI, or mergeability
	ItemMerging ItemState = "merging" // gh pr merge succeeded; waiting for poll to see it merged
	ItemMerged  ItemState = "merged"  // poll saw it merged
	ItemPaused  ItemState = "paused"  // head SHA changed; waiting for re-approval
	ItemStopped ItemState = "stopped" // stopped on a problem
)

// Method is how GitHub merges a pull request.
type Method string

const (
	MethodNone Method = ""
	Rebase     Method = "rebase"
	Squash     Method = "squash"
	Merge      Method = "merge"
)

// AllowedMethods are the merge methods a GitHub repository allows.
type AllowedMethods struct {
	Rebase bool `json:"rebase,omitempty"`
	Squash bool `json:"squash,omitempty"`
	Merge  bool `json:"merge,omitempty"`
}

// PRSnapshot is what Tracks read from GitHub for a pull request: its
// state and health, the repo's allowed merge methods, and whether its
// history contains merge commits.
type PRSnapshot struct {
	PR              track.PR
	Allowed         AllowedMethods
	HasMergeCommits bool
}

// Item is one PR in a merge plan, pinned to its approved commit SHA.
type Item struct {
	Position   int       `json:"position"`
	URL        string    `json:"url"`
	Repo       string    `json:"repo"`
	Number     int       `json:"number"`
	HeadBranch string    `json:"head_branch,omitempty"`
	SHA        string    `json:"sha"`
	PendingSHA string    `json:"pending_sha,omitempty"`
	State      ItemState `json:"state"`
	Reason     string    `json:"reason,omitempty"`
}

// Plan is an ordered list of PRs for Tracks to merge.
type Plan struct {
	ID         int64     `json:"id"`
	Track      string    `json:"track"`
	State      State     `json:"state"`
	DecisionID int64     `json:"decision_id,omitempty"`
	Items      []Item    `json:"items"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// CheckProposer says why t's agent may not propose a merge plan, nil
// when it may: a main track or a plain Work track, while open.
func CheckProposer(t track.Track) error {
	switch {
	case side.Is(t):
		return errors.New("a side track doesn't propose a merge plan: report to your main track instead")
	case t.Kind != track.Work:
		return fmt.Errorf("a %s track doesn't propose a merge plan", t.Kind)
	case !t.Open():
		return errors.New("the track has ended")
	}
	return nil
}

// ParsePRs parses and deduplicates PR URLs in order.
func ParsePRs(urls []string) ([]track.PR, error) {
	if len(urls) == 0 {
		return nil, errors.New("a merge plan needs at least one pull request")
	}
	seen := map[string]bool{}
	out := make([]track.PR, 0, len(urls))
	for _, raw := range urls {
		pr, ok := track.ParsePR(strings.TrimSpace(raw))
		if !ok {
			return nil, fmt.Errorf("%q isn't a GitHub pull request URL", raw)
		}
		if seen[pr.URL] {
			return nil, fmt.Errorf("pull request %s#%d is listed twice", pr.Repo, pr.Number)
		}
		seen[pr.URL] = true
		out = append(out, pr)
	}
	return out, nil
}

// PickMethod chooses the merge method for a PR given the repo's allowed
// methods and whether the PR's history has merge commits. Rebase is
// preferred when allowed and usable. When no method works, it returns
// MethodNone and explains why.
func PickMethod(allowed AllowedMethods, hasMergeCommits bool) (Method, string) {
	switch {
	case allowed.Rebase && !hasMergeCommits:
		return Rebase, ""
	case allowed.Squash:
		return Squash, ""
	case allowed.Merge:
		return Merge, ""
	case allowed.Rebase && hasMergeCommits:
		return MethodNone, "PR has merge commits and the repo only allows rebase merges"
	default:
		return MethodNone, "the repo allows no merge method Tracks can use"
	}
}

// ActionKind is what the daemon should do for an approved plan on a
// poll tick.
type ActionKind int

const (
	ActionNone       ActionKind = iota // wait for the next poll
	ActionMarkMerged                   // poll saw the PR merged
	ActionMerge                        // ready to merge via gh pr merge
	ActionPause                        // head SHA changed; open re-approval gate
	ActionStop                         // problem; stop plan and wake main track
)

// Action is one step of driving an approved merge plan.
type Action struct {
	Kind   ActionKind
	Index  int
	Done   bool // for ActionMarkMerged: true when all items are now merged
	URL    string
	Method Method
	SHA    string
	NewSHA string
	Reason string
}

// Step decides the next action for plan given fresh GitHub snapshots.
// It inspects the first unmerged PR in order and never skips ahead.
func Step(plan Plan, snaps map[string]PRSnapshot) Action {
	if plan.State != Approved {
		return Action{Kind: ActionNone}
	}
	idx := -1
	for i, it := range plan.Items {
		if it.State != ItemMerged {
			idx = i
			break
		}
	}
	if idx < 0 {
		return Action{Kind: ActionNone}
	}
	it := plan.Items[idx]
	snap, ok := snaps[it.URL]
	if !ok {
		return Action{Kind: ActionNone}
	}
	if snap.PR.State == track.PRMerged {
		return Action{Kind: ActionMarkMerged, Index: idx, Done: allMergedAfter(plan.Items, idx)}
	}
	if it.State == ItemMerging {
		if snap.PR.State == track.PRClosed {
			return Action{Kind: ActionStop, Index: idx, Reason: "was closed without merging"}
		}
		return Action{Kind: ActionNone}
	}
	if snap.PR.State == track.PRClosed {
		return Action{Kind: ActionStop, Index: idx, Reason: "was closed without merging"}
	}
	// If this PR is still targeting an earlier PR's head branch in the
	// same repo, wait for restacking and retargeting to finish so we
	// never merge it into an already-merged feature branch.
	if stackedOnEarlier(plan.Items[:idx], it.Repo, snap.PR.Health.Base) {
		return Action{Kind: ActionNone}
	}
	if snap.PR.Health.Head != "" && snap.PR.Health.Head != it.SHA {
		return Action{
			Kind:   ActionPause,
			Index:  idx,
			NewSHA: snap.PR.Health.Head,
			Reason: fmt.Sprintf("head commit changed (%s → %s)", ShortSHA(it.SHA), ShortSHA(snap.PR.Health.Head)),
		}
	}
	if snap.PR.State == track.PRDraft {
		return Action{Kind: ActionStop, Index: idx, Reason: "is a draft"}
	}
	if snap.PR.Health.Checks == track.ChecksFailing {
		return Action{Kind: ActionStop, Index: idx, Reason: failingReason(snap.PR.Health.Failing)}
	}
	if snap.PR.Health.Mergeable == track.MergeConflicts {
		return Action{Kind: ActionStop, Index: idx, Reason: conflictsReason(snap.PR.Health.Base)}
	}
	method, why := PickMethod(snap.Allowed, snap.HasMergeCommits)
	if method == MethodNone {
		return Action{Kind: ActionStop, Index: idx, Reason: why}
	}
	if snap.PR.Health.Checks == track.ChecksNone {
		return Action{Kind: ActionStop, Index: idx, Reason: "no CI checks reported: Tracks merges only green PRs"}
	}
	if snap.PR.Health.Checks != track.ChecksPassing {
		return Action{Kind: ActionNone}
	}
	if snap.PR.Health.Mergeable != track.MergeClean {
		return Action{Kind: ActionNone}
	}
	if it.SHA == "" {
		return Action{Kind: ActionStop, Index: idx, Reason: "has no pinned commit"}
	}
	return Action{
		Kind:   ActionMerge,
		Index:  idx,
		URL:    it.URL,
		Method: method,
		SHA:    it.SHA,
	}
}

func stackedOnEarlier(earlier []Item, repo, base string) bool {
	if base == "" {
		return false
	}
	for _, prev := range earlier {
		if strings.EqualFold(prev.Repo, repo) && prev.HeadBranch != "" && prev.HeadBranch == base {
			return true
		}
	}
	return false
}

func allMergedAfter(items []Item, idx int) bool {
	for _, it := range items[idx+1:] {
		if it.State != ItemMerged {
			return false
		}
	}
	return true
}

// ShortSHA is the first 7 characters of sha, or "-" if empty.
func ShortSHA(sha string) string {
	if sha == "" {
		return "-"
	}
	return sha[:min(7, len(sha))]
}

func failingReason(names []string) string {
	if len(names) == 0 {
		return "CI failed"
	}
	if len(names) > 5 {
		return fmt.Sprintf("CI failed: %s and %d more", strings.Join(names[:5], ", "), len(names)-5)
	}
	return "CI failed: " + strings.Join(names, ", ")
}

func conflictsReason(base string) string {
	if base != "" {
		return "has conflicts with " + base
	}
	return "has conflicts with its base"
}
