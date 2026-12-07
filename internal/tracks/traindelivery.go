package tracks

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/train"
)

// A plugin train that reported sits idle in its pane, its Claude waiting
// for the next prompt. The track's follow-ups (kind message) to it wake
// it there: the same pointer a track gets, typed in once the message has
// waited pointerGrace and nothing holds it back. A one-shot train has no
// turn hooks, so its report stands for the turn's end: it's idle once
// reported, working again from the pointer until its next report, which
// replaces the last.

// wakeTrains points each idle plugin train of the open tracks to the
// messages it hasn't read.
func (s *Service) wakeTrains(ctx context.Context, open []track.Track) error {
	if s.Reviewers == nil || s.HooksDir == "" {
		return nil
	}
	panes, err := s.Reviewers.Reviewers()
	if err != nil {
		return err
	}
	var errs []error
	for _, t := range open {
		if len(panes[t.ID]) == 0 || s.isBusy(t.ID) {
			continue
		}
		if err := s.wakeTrainsOf(ctx, t.ID, panes[t.ID]); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", t.Name, err))
		}
	}
	return errors.Join(errs...)
}

func (s *Service) wakeTrainsOf(ctx context.Context, id string, panes []ReviewerState) error {
	s.reviewMu.Lock()
	runs, err := s.reviewerRuns(id, panes)
	s.reviewMu.Unlock()
	if err != nil {
		return err
	}
	s.forgetEndedTrains(id, runs)
	var errs []error
	for _, run := range runs {
		if run.agent == train.Reviewer || run.sessErr != nil || !run.sess.ReadsRelay || run.facts.Exited || run.facts.Report == "" {
			continue
		}
		if err := s.wakeTrain(ctx, id, run); err != nil {
			errs = append(errs, fmt.Errorf("@%s: %w", run.handle, err))
		}
	}
	return errors.Join(errs...)
}

// forgetEndedTrains drops what track id's trains that ended were pointed to.
func (s *Service) forgetEndedTrains(id string, runs []reviewerRunState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for key := range s.trainPointed {
		handle, ours := strings.CutPrefix(key, id+"/")
		if ours && !slices.ContainsFunc(runs, func(r reviewerRunState) bool { return r.handle == handle }) {
			delete(s.trainPointed, key)
		}
	}
}

// wakeTrain points the idle train on run to its due messages: its
// report is taken away as the pointer goes in, so it shows working.
func (s *Service) wakeTrain(ctx context.Context, id string, run reviewerRunState) error {
	key := id + "/" + run.handle
	s.mu.Lock()
	if s.trainPointed == nil {
		s.trainPointed = map[string]int64{}
	}
	pointed := s.trainPointed[key]
	s.mu.Unlock()

	unread, err := s.Store.RelayUnread(ctx, id, run.handle)
	if err != nil {
		return err
	}
	now := s.now()
	var due []relay.Message
	for _, m := range unread {
		if m.Kind != relay.Notice && m.ID > pointed && now.Sub(m.At) >= pointerGrace {
			due = append(due, m)
		}
	}
	if len(due) == 0 {
		return nil
	}
	// The user's overlay open on its pane is the user typing there: the
	// pointer would land in their input.
	r, err := s.Reviewers.Reviewer(id, run.handle)
	if err != nil || r.Pane == "" || r.Exited {
		return err
	}
	if (relay.Blockers{Typing: r.Attached}).Why() != "" {
		return nil
	}

	s.reviewMu.Lock()
	defer s.reviewMu.Unlock()
	dir := s.trainDir(id, run.handle)
	reportPath, outcomePath := filepath.Join(dir, "report.md"), filepath.Join(dir, "report.outcome")
	report, err := os.ReadFile(reportPath)
	if err != nil {
		// It started a turn meanwhile, or ended.
		return nil
	}
	outcome, _ := os.ReadFile(outcomePath)
	if err := os.Remove(reportPath); err != nil {
		return err
	}
	_ = os.Remove(outcomePath)
	if err := s.Reviewers.TypeReviewer(r.Pane, relay.TrainPointer(due)); err != nil {
		_ = writeWhole(reportPath, string(report))
		if len(outcome) > 0 {
			_ = writeWhole(outcomePath, string(outcome))
		}
		return err
	}
	s.mu.Lock()
	s.trainPointed[key] = due[len(due)-1].ID
	s.mu.Unlock()
	if s.Changes != nil {
		s.Changes.Notify()
	}
	return nil
}
