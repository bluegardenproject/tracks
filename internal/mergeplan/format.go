package mergeplan

import (
	"fmt"
	"strings"

	"github.com/bluegardenproject/tracks/internal/decision"
	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/track"
)

// GateDecision builds the approval decision for a newly proposed merge
// plan: a table of all PRs in order with CI, conflicts, mergeability
// and commit SHA, and Approve / Deny options.
func GateDecision(planID int64, items []Item, snaps map[string]PRSnapshot) decision.Request {
	q := fmt.Sprintf("Approve merge plan #%d (%d PRs)?", planID, len(items))
	if len(items) == 1 {
		q = fmt.Sprintf("Approve merge plan #%d (1 PR)?", planID)
	}
	refs := make([]string, 0, min(len(items), relay.MaxRefs))
	for _, it := range items {
		if len(refs) >= relay.MaxRefs {
			break
		}
		refs = append(refs, it.URL)
	}
	return decision.Request{
		Question: q,
		Body:     GateTable(items, snaps),
		Options:  []string{ApproveOption, DenyOption},
		Refs:     refs,
	}
}

// ReapproveDecision builds the re-approval decision when a PR in an
// approved plan gets new commits after approval.
func ReapproveDecision(planID int64, it Item, snap PRSnapshot) decision.Request {
	newSHA := snap.PR.Health.Head
	if newSHA == "" {
		newSHA = it.PendingSHA
	}
	q := fmt.Sprintf("Merge plan #%d: %s#%d has new commits (%s → %s). Approve?",
		planID, it.Repo, it.Number, ShortSHA(it.SHA), ShortSHA(newSHA))
	pinned := it
	pinned.SHA = newSHA
	body := GateTable([]Item{pinned}, map[string]PRSnapshot{it.URL: snap})
	return decision.Request{
		Question: q,
		Body:     body,
		Options:  []string{ApproveOption, DenyOption},
		Refs:     []string{it.URL},
	}
}

// GateTable formats items and their GitHub snapshots as a plain-text
// table for the Relay Station decision body.
func GateTable(items []Item, snaps map[string]PRSnapshot) string {
	type row struct {
		num, pr, sha, ci, conflicts, merge string
	}
	rows := make([]row, 0, len(items)+1)
	rows = append(rows, row{"#", "PR", "Commit", "CI", "Conflicts", "Merge"})
	for i, it := range items {
		snap := snaps[it.URL]
		sha := it.SHA
		if sha == "" {
			sha = snap.PR.Health.Head
		}
		rows = append(rows, row{
			num:       fmt.Sprintf("%d", i+1),
			pr:        fmt.Sprintf("%s#%d", it.Repo, it.Number),
			sha:       ShortSHA(sha),
			ci:        ciLabel(snap.PR.Health),
			conflicts: conflictsLabel(snap.PR.Health.Mergeable),
			merge:     mergeLabel(snap),
		})
	}
	wNum, wPR, wSHA, wCI, wConf := 0, 0, 0, 0, 0
	for _, r := range rows {
		wNum = max(wNum, len(r.num))
		wPR = max(wPR, len(r.pr))
		wSHA = max(wSHA, len(r.sha))
		wCI = max(wCI, len(r.ci))
		wConf = max(wConf, len(r.conflicts))
	}
	var b strings.Builder
	for i, r := range rows {
		if i > 0 {
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "%-*s  %-*s  %-*s  %-*s  %-*s  %s",
			wNum, r.num, wPR, r.pr, wSHA, r.sha, wCI, r.ci, wConf, r.conflicts, r.merge)
	}
	return b.String()
}

func ciLabel(h track.Health) string {
	switch h.Checks {
	case track.ChecksPassing:
		return "green"
	case track.ChecksPending:
		return "pending"
	case track.ChecksFailing:
		if len(h.Failing) > 0 {
			return "failing (" + strings.Join(h.Failing[:min(3, len(h.Failing))], ", ") + ")"
		}
		return "failing"
	default:
		return "none"
	}
}

func conflictsLabel(m track.Mergeable) string {
	switch m {
	case track.MergeClean:
		return "none"
	case track.MergeConflicts:
		return "conflicts"
	default:
		return "unknown"
	}
}

func mergeLabel(snap PRSnapshot) string {
	switch snap.PR.State {
	case track.PRMerged:
		return "already merged"
	case track.PRClosed:
		return "closed"
	case track.PRDraft:
		method, why := PickMethod(snap.Allowed, snap.HasMergeCommits)
		if method == MethodNone {
			return "draft; " + why
		}
		return "draft (can be merged by " + string(method) + " once ready)"
	}
	method, why := PickMethod(snap.Allowed, snap.HasMergeCommits)
	if method == MethodNone {
		return "cannot merge: " + why
	}
	return "can be merged by " + string(method)
}

// Proposed is what tracks merge plan prints once a plan is open for
// approval.
func Proposed(p Plan) string {
	return fmt.Sprintf("Merge plan #%d is open for approval in the Relay Station (decision #%d).", p.ID, p.DecisionID)
}

// FormatList formats a track's merge plans for `tracks merge list`.
func FormatList(plans []Plan) string {
	if len(plans) == 0 {
		return "No merge plans."
	}
	var b strings.Builder
	for i, p := range plans {
		if i > 0 {
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "Plan #%d (%s)", p.ID, p.State)
		if p.DecisionID != 0 {
			fmt.Fprintf(&b, " · decision #%d", p.DecisionID)
		}
		for j, it := range p.Items {
			fmt.Fprintf(&b, "\n  %d. %s#%d  %s  %s", j+1, it.Repo, it.Number, ShortSHA(it.SHA), it.State)
			if it.Reason != "" {
				fmt.Fprintf(&b, " — %s", it.Reason)
			}
		}
	}
	return b.String()
}

// PlanStatus is p's state as a UI badge.
func PlanStatus(p Plan) track.Status {
	switch p.State {
	case Pending:
		return track.Status{ID: "pending", Label: "waiting approval", Badge: track.BadgeWarning}
	case Approved:
		return track.Status{ID: "approved", Label: "approved", Badge: track.BadgeInfo}
	case Paused:
		return track.Status{ID: "paused", Label: "paused", Badge: track.BadgeWarning}
	case Stopped:
		return track.Status{ID: "stopped", Label: "stopped", Badge: track.BadgeDanger}
	case Done:
		return track.Status{ID: "done", Label: "done", Badge: track.BadgeSuccess}
	default:
		return track.Status{ID: "cancelled", Label: "cancelled", Badge: track.BadgeInfo}
	}
}

// ItemStatus is it's state as a UI badge.
func ItemStatus(it Item) track.Status {
	switch it.State {
	case ItemMerged:
		return track.Status{ID: "merged", Label: "merged", Badge: track.BadgeSuccess}
	case ItemMerging:
		return track.Status{ID: "merging", Label: "merging", Badge: track.BadgeInfo}
	case ItemPaused:
		return track.Status{ID: "paused", Label: "paused", Badge: track.BadgeWarning}
	case ItemStopped:
		return track.Status{ID: "stopped", Label: "stopped", Badge: track.BadgeDanger}
	default:
		return track.Status{ID: "waiting", Label: "waiting", Badge: track.BadgeInfo}
	}
}
