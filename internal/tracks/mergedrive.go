package tracks

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/bluegardenproject/tracks/internal/mergeplan"
	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/store"
)

// driveMergePlans advances every approved merge plan using the fresh
// GitHub snapshots from a poll tick. Only approved plans run, only
// while the GitHub setting is on, and every merge pins the approved SHA.
func (s *Service) driveMergePlans(ctx context.Context, answer Answer) error {
	if s.GitHub == nil {
		return nil
	}
	s.mergeMu.Lock()
	active, err := s.Store.ActiveMergePlans(ctx)
	if err != nil {
		s.mergeMu.Unlock()
		return err
	}
	var approvedIDs []int64
	for _, p := range active {
		if p.State == mergeplan.Approved {
			approvedIDs = append(approvedIDs, p.ID)
		}
	}
	if len(approvedIDs) == 0 {
		s.mergeMu.Unlock()
		return nil
	}
	gh, err := s.githubSettings()
	if err != nil {
		// Settings unreadable: never merge on its own.
		s.mergeMu.Unlock()
		return nil
	}
	if !gh.MergesPlans() {
		// Setting was turned off after approval: stop approved plans.
		var errs []error
		for _, p := range active {
			if p.State != mergeplan.Approved {
				continue
			}
			p.State = mergeplan.Stopped
			p.UpdatedAt = s.now()
			for i := range p.Items {
				if p.Items[i].State != mergeplan.ItemMerged {
					p.Items[i].State = mergeplan.ItemStopped
					p.Items[i].Reason = `merge plans are off in Settings → GitHub`
					break
				}
			}
			errs = append(errs, s.Store.SaveMergePlan(ctx, p))
			errs = append(errs, s.postTracks(ctx, p.Track,
				fmt.Sprintf("Merge plan #%d stopped: \"Let Tracks merge approved plans\" is off in Settings → GitHub.", p.ID),
				relay.Event, relay.Blocked, ""))
		}
		s.mergeMu.Unlock()
		return errors.Join(errs...)
	}
	s.mergeMu.Unlock()

	snaps := make(map[string]mergeplan.PRSnapshot, len(answer.PRs))
	for url, f := range answer.PRs {
		snaps[url] = mergeplan.PRSnapshot{
			PR:              f.PR,
			Allowed:         f.Allowed,
			HasMergeCommits: f.HasMergeCommits,
		}
	}

	var errs []error
	for _, id := range approvedIDs {
		if err := s.driveOnePlan(ctx, id, snaps); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (s *Service) driveOnePlan(ctx context.Context, planID int64, snaps map[string]mergeplan.PRSnapshot) error {
	for {
		s.mergeMu.Lock()
		plan, err := s.Store.MergePlan(ctx, planID)
		if errors.Is(err, store.ErrNotFound) || (err == nil && plan.State != mergeplan.Approved) {
			s.mergeMu.Unlock()
			return nil
		}
		if err != nil {
			s.mergeMu.Unlock()
			return err
		}
		act := mergeplan.Step(plan, snaps)
		switch act.Kind {
		case mergeplan.ActionNone:
			s.mergeMu.Unlock()
			return nil

		case mergeplan.ActionMarkMerged:
			mergedRepo := plan.Items[act.Index].Repo
			plan.Items[act.Index].State = mergeplan.ItemMerged
			plan.Items[act.Index].Reason = ""
			plan.UpdatedAt = s.now()
			if act.Done {
				plan.State = mergeplan.Done
				err := s.Store.SaveMergePlan(ctx, plan)
				s.mergeMu.Unlock()
				if err != nil {
					return err
				}
				return s.postTracks(ctx, plan.Track,
					fmt.Sprintf("Merge plan #%d is done: all %d PRs merged.", plan.ID, len(plan.Items)),
					relay.Notice, relay.Done, "")
			}
			sameRepoNext := nextUnmergedInRepo(plan.Items, act.Index, mergedRepo)
			err := s.Store.SaveMergePlan(ctx, plan)
			s.mergeMu.Unlock()
			if err != nil {
				return err
			}
			// Wait for the next poll when the next PR is in the same repo
			// so GitHub recomputes mergeability and restacking can run.
			if sameRepoNext {
				return nil
			}

		case mergeplan.ActionPause:
			it := &plan.Items[act.Index]
			it.State = mergeplan.ItemPaused
			it.PendingSHA = act.NewSHA
			it.Reason = act.Reason
			plan.State = mergeplan.Paused
			plan.UpdatedAt = s.now()
			d, err := s.OpenDecision(ctx, plan.Track, mergeplan.Topic, mergeplan.ReapproveDecision(plan.ID, *it, snaps[it.URL]))
			if err != nil {
				s.mergeMu.Unlock()
				return err
			}
			plan.DecisionID = d.ID
			err = s.Store.SaveMergePlan(ctx, plan)
			s.mergeMu.Unlock()
			if err != nil {
				return err
			}
			return s.postTracks(ctx, plan.Track,
				fmt.Sprintf("Merge plan #%d paused at %s#%d: %s. Waiting for approval in the Relay Station (decision #%d).",
					plan.ID, it.Repo, it.Number, act.Reason, d.ID),
				relay.Notice, "", it.URL)

		case mergeplan.ActionStop:
			it := &plan.Items[act.Index]
			it.State = mergeplan.ItemStopped
			it.Reason = act.Reason
			plan.State = mergeplan.Stopped
			plan.UpdatedAt = s.now()
			err := s.Store.SaveMergePlan(ctx, plan)
			s.mergeMu.Unlock()
			if err != nil {
				return err
			}
			return s.postTracks(ctx, plan.Track,
				fmt.Sprintf("Merge plan #%d stopped at %s#%d: %s. Fix it and run `tracks merge resume %d`, or `tracks merge cancel %d`.",
					plan.ID, it.Repo, it.Number, act.Reason, plan.ID, plan.ID),
				relay.Event, relay.Blocked, it.URL)

		case mergeplan.ActionMerge:
			// Release mergeMu while gh pr merge runs so CancelMergePlan
			// and Report aren't blocked; re-read under mergeMu after so
			// a concurrent cancellation is never overwritten.
			s.mergeMu.Unlock()
			mergeErr := s.GitHub.MergePR(ctx, act.URL, act.Method, act.SHA)

			s.mergeMu.Lock()
			latest, err := s.Store.MergePlan(ctx, planID)
			if errors.Is(err, store.ErrNotFound) || (err == nil && latest.State != mergeplan.Approved) {
				s.mergeMu.Unlock()
				return nil
			}
			if err != nil {
				s.mergeMu.Unlock()
				return err
			}
			it := &latest.Items[act.Index]
			if mergeErr != nil {
				it.State = mergeplan.ItemStopped
				it.Reason = "merge refused: " + firstLine(mergeErr.Error())
				latest.State = mergeplan.Stopped
				latest.UpdatedAt = s.now()
				saveErr := s.Store.SaveMergePlan(ctx, latest)
				s.mergeMu.Unlock()
				if saveErr != nil {
					return saveErr
				}
				return s.postTracks(ctx, latest.Track,
					fmt.Sprintf("Merge plan #%d stopped at %s#%d: %s. Fix it and run `tracks merge resume %d`, or `tracks merge cancel %d`.",
						latest.ID, it.Repo, it.Number, it.Reason, latest.ID, latest.ID),
					relay.Event, relay.Blocked, it.URL)
			}
			it.State = mergeplan.ItemMerging
			it.Reason = ""
			latest.UpdatedAt = s.now()
			saveErr := s.Store.SaveMergePlan(ctx, latest)
			s.mergeMu.Unlock()
			return saveErr
		}
	}
}

func nextUnmergedInRepo(items []mergeplan.Item, after int, repo string) bool {
	for _, it := range items[after+1:] {
		if it.State != mergeplan.ItemMerged {
			return strings.EqualFold(it.Repo, repo)
		}
	}
	return false
}

func (s *Service) postTracks(ctx context.Context, trackID, body string, kind relay.Kind, outcome relay.Outcome, prURL string) error {
	m := relay.Message{
		From:    relay.TracksHandle,
		To:      relay.TrackHandle,
		Kind:    kind,
		Body:    body,
		Outcome: outcome,
		At:      s.now(),
	}
	if prURL != "" {
		if refs := (relay.Refs{PRs: []string{prURL}}); relay.CheckRefs(refs) == nil {
			m.Refs = refs
		}
	}
	_, err := s.Store.AddRelayMessage(ctx, trackID, m)
	return err
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return line
}
