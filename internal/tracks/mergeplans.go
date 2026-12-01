package tracks

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/bluegardenproject/tracks/internal/decision"
	"github.com/bluegardenproject/tracks/internal/mergeplan"
	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/track"
)

const errMergePlansOff Problem = `Merge plans are off in Settings → GitHub ("Let Tracks merge approved plans"). Tell the user when PRs are ready instead.`

// ProposeMergePlan reads each PR's current state from GitHub, stores a
// new merge plan pinned to each PR's current head SHA, and opens a
// decision in the Relay Station for the user to approve or deny.
func (s *Service) ProposeMergePlan(ctx context.Context, id string, urls []string) (mergeplan.Plan, error) {
	t, err := s.relayTrack(ctx, id)
	if err != nil {
		return mergeplan.Plan{}, err
	}
	if err := mergeplan.CheckProposer(t); err != nil {
		return mergeplan.Plan{}, sentence(err)
	}
	gh, err := s.githubSettings()
	if err != nil || !gh.MergesPlans() {
		return mergeplan.Plan{}, errMergePlansOff
	}
	prs, err := mergeplan.ParsePRs(urls)
	if err != nil {
		return mergeplan.Plan{}, sentence(err)
	}
	if s.GitHub == nil {
		return mergeplan.Plan{}, Problem("GitHub access isn't available.")
	}
	ans, err := s.GitHub.Poll(ctx, Query{PRs: prs})
	if errors.Is(err, ErrNoGH) {
		return mergeplan.Plan{}, Problem(ErrNoGH.Error() + ".")
	}
	snaps := make(map[string]mergeplan.PRSnapshot, len(prs))
	var missing []string
	for _, pr := range prs {
		f, ok := ans.PRs[pr.URL]
		if !ok {
			missing = append(missing, fmt.Sprintf("%s#%d", pr.Repo, pr.Number))
			continue
		}
		snaps[pr.URL] = mergeplan.PRSnapshot{
			PR:              f.PR,
			Allowed:         f.Allowed,
			HasMergeCommits: f.HasMergeCommits,
		}
	}
	if len(missing) > 0 {
		msg := fmt.Sprintf("Couldn't read %s from GitHub", strings.Join(missing, ", "))
		if err != nil {
			msg += ": " + firstLine(err.Error())
		}
		return mergeplan.Plan{}, Problem(msg + ".")
	}

	items := make([]mergeplan.Item, len(prs))
	unmerged := 0
	for i, pr := range prs {
		snap := snaps[pr.URL]
		st := mergeplan.ItemWaiting
		if snap.PR.State == track.PRMerged {
			st = mergeplan.ItemMerged
		} else {
			unmerged++
		}
		items[i] = mergeplan.Item{
			Position:   i,
			URL:        pr.URL,
			Repo:       pr.Repo,
			Number:     pr.Number,
			HeadBranch: snap.PR.Health.HeadBranch,
			SHA:        snap.PR.Health.Head,
			State:      st,
		}
	}
	if unmerged == 0 {
		return mergeplan.Plan{}, Problem("All of those pull requests are already merged.")
	}

	s.mergeMu.Lock()
	defer s.mergeMu.Unlock()
	now := s.now()
	plan, err := s.Store.AddMergePlan(ctx, mergeplan.Plan{
		Track:     t.ID,
		State:     mergeplan.Pending,
		Items:     items,
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		return mergeplan.Plan{}, err
	}
	d, err := s.OpenDecision(ctx, t.ID, mergeplan.Topic, mergeplan.GateDecision(plan.ID, plan.Items, snaps))
	if err != nil {
		plan.State = mergeplan.Cancelled
		plan.UpdatedAt = s.now()
		_ = s.Store.SaveMergePlan(ctx, plan)
		return mergeplan.Plan{}, err
	}
	plan.DecisionID = d.ID
	plan.UpdatedAt = s.now()
	if err := s.Store.SaveMergePlan(ctx, plan); err != nil {
		_ = s.Store.WithdrawDecision(ctx, d.ID, s.now())
		return mergeplan.Plan{}, err
	}
	return plan, nil
}

// MergePlans returns track id's merge plans, oldest first.
func (s *Service) MergePlans(ctx context.Context, id string) ([]mergeplan.Plan, error) {
	if _, err := s.relayTrack(ctx, id); err != nil {
		return nil, err
	}
	return s.Store.TrackMergePlans(ctx, id)
}

// ResumeMergePlan resumes a stopped merge plan of track id after its
// main track fixed the problem. Each PR keeps its pinned commit SHA;
// if new commits were pushed, the next poll pauses for re-approval.
func (s *Service) ResumeMergePlan(ctx context.Context, id string, planID int64) (mergeplan.Plan, error) {
	if _, err := s.relayTrack(ctx, id); err != nil {
		return mergeplan.Plan{}, err
	}
	gh, err := s.githubSettings()
	if err != nil || !gh.MergesPlans() {
		return mergeplan.Plan{}, errMergePlansOff
	}
	s.mergeMu.Lock()
	defer s.mergeMu.Unlock()
	plan, err := s.trackMergePlan(ctx, id, planID)
	if err != nil {
		return mergeplan.Plan{}, err
	}
	if plan.State != mergeplan.Stopped {
		return mergeplan.Plan{}, Problem(fmt.Sprintf("Merge plan #%d is %s, not stopped.", plan.ID, plan.State))
	}
	for i := range plan.Items {
		if plan.Items[i].State == mergeplan.ItemStopped {
			plan.Items[i].State = mergeplan.ItemWaiting
			plan.Items[i].Reason = ""
		}
	}
	plan.State = mergeplan.Approved
	plan.UpdatedAt = s.now()
	if err := s.Store.SaveMergePlan(ctx, plan); err != nil {
		return mergeplan.Plan{}, err
	}
	return plan, nil
}

// CancelMergePlan cancels an active merge plan of track id, withdrawing
// any open decision. When byUser is true (from the Relay Station UI),
// an @tracks event tells the main track.
func (s *Service) CancelMergePlan(ctx context.Context, id string, planID int64, byUser bool) (mergeplan.Plan, error) {
	s.mergeMu.Lock()
	plan, err := s.trackMergePlan(ctx, id, planID)
	if err != nil {
		s.mergeMu.Unlock()
		return mergeplan.Plan{}, err
	}
	if !plan.State.Active() {
		s.mergeMu.Unlock()
		return mergeplan.Plan{}, Problem(fmt.Sprintf("Merge plan #%d is already %s.", plan.ID, plan.State))
	}
	if plan.DecisionID != 0 {
		if err := s.Store.WithdrawDecision(ctx, plan.DecisionID, s.now()); err != nil && !errors.Is(err, store.ErrSettled) {
			s.mergeMu.Unlock()
			return mergeplan.Plan{}, err
		}
	}
	plan.State = mergeplan.Cancelled
	plan.DecisionID = 0
	plan.UpdatedAt = s.now()
	if err := s.Store.SaveMergePlan(ctx, plan); err != nil {
		s.mergeMu.Unlock()
		return mergeplan.Plan{}, err
	}
	s.mergeMu.Unlock()
	if byUser {
		_ = s.postTracks(ctx, plan.Track, fmt.Sprintf("The user cancelled merge plan #%d.", plan.ID), relay.Event, "", "")
	}
	return plan, nil
}

func (s *Service) trackMergePlan(ctx context.Context, id string, planID int64) (mergeplan.Plan, error) {
	p, err := s.Store.MergePlan(ctx, planID)
	if errors.Is(err, store.ErrNotFound) || err == nil && p.Track != id {
		return mergeplan.Plan{}, Problem(fmt.Sprintf("This track has no merge plan #%d.", planID))
	}
	return p, err
}

// handleMergeDecision applies the user's answer to a merge plan's
// decision gate (initial approval or re-approval after new commits).
func (s *Service) handleMergeDecision(ctx context.Context, d decision.Decision) {
	s.mergeMu.Lock()
	defer s.mergeMu.Unlock()
	plan, err := s.Store.MergePlanByDecision(ctx, d.ID)
	if err != nil {
		return
	}
	if plan.State != mergeplan.Pending && plan.State != mergeplan.Paused {
		return
	}
	plan.DecisionID = 0
	plan.UpdatedAt = s.now()

	if d.Answer != mergeplan.ApproveOption {
		plan.State = mergeplan.Cancelled
		_ = s.Store.SaveMergePlan(ctx, plan)
		msg := fmt.Sprintf("Merge plan #%d was denied.", plan.ID)
		if reply := strings.TrimSpace(d.Reply); reply != "" {
			msg += " The user said: " + reply
		}
		_ = s.postTracks(ctx, plan.Track, msg, relay.Event, "", "")
		return
	}

	if plan.State == mergeplan.Pending {
		plan.State = mergeplan.Approved
		_ = s.Store.SaveMergePlan(ctx, plan)
		msg := fmt.Sprintf("Merge plan #%d approved. Tracks will merge its PRs in order as each is ready.", plan.ID)
		if reply := strings.TrimSpace(d.Reply); reply != "" {
			msg += " The user said: " + reply
		}
		_ = s.postTracks(ctx, plan.Track, msg, relay.Notice, "", "")
		return
	}

	// Re-approval of a paused PR: promote PendingSHA into the pinned SHA.
	var resumed *mergeplan.Item
	for i := range plan.Items {
		if plan.Items[i].State == mergeplan.ItemPaused {
			if plan.Items[i].PendingSHA != "" {
				plan.Items[i].SHA = plan.Items[i].PendingSHA
				plan.Items[i].PendingSHA = ""
			}
			plan.Items[i].State = mergeplan.ItemWaiting
			plan.Items[i].Reason = ""
			resumed = &plan.Items[i]
			break
		}
	}
	plan.State = mergeplan.Approved
	_ = s.Store.SaveMergePlan(ctx, plan)
	msg := fmt.Sprintf("Merge plan #%d re-approved and resumed.", plan.ID)
	if resumed != nil {
		msg = fmt.Sprintf("Merge plan #%d: new commit %s on %s#%d approved. Resuming.",
			plan.ID, mergeplan.ShortSHA(resumed.SHA), resumed.Repo, resumed.Number)
	}
	if reply := strings.TrimSpace(d.Reply); reply != "" {
		msg += " The user said: " + reply
	}
	_ = s.postTracks(ctx, plan.Track, msg, relay.Notice, "", "")
}
