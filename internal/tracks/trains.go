package tracks

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/bluegardenproject/tracks/internal/agents"
	"github.com/bluegardenproject/tracks/internal/agents/claude"
	"github.com/bluegardenproject/tracks/internal/agents/cursor"
	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/train"
)

// Trains are track id's trains, with their status: its reviewers,
// while their sessions are open.
func (s *Service) Trains(ctx context.Context, id string) ([]train.Train, error) {
	if _, err := s.Store.Track(ctx, id); errors.Is(err, store.ErrNotFound) {
		return nil, Problem("That track is gone.")
	} else if err != nil {
		return nil, err
	}
	if s.Reviewers == nil || s.HooksDir == "" {
		return nil, nil
	}
	// The panes and the runs are read together, as StartReview and
	// CloseReviewer change them together.
	s.reviewMu.Lock()
	panes, err := s.Reviewers.Reviewers()
	if err != nil {
		s.reviewMu.Unlock()
		return nil, err
	}
	runs, err := s.reviewerRuns(id, panes[id])
	s.reviewMu.Unlock()
	if err != nil {
		return nil, err
	}
	recs, err := s.trainRecords(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.reviewerTrains(id, runs, recs), nil
}

// reviewerRunState is what a train's pane and run say of it.
type reviewerRunState struct {
	r       ReviewerState
	facts   train.ReviewerFacts
	sess    reviewSession
	sessErr error
	handle  string
	agent   train.Agent
	target  string
	outcome string
	// run names the train run, for telling a train waiting on the
	// user once a run.
	run string
}

// reviewerRuns are the runs of track id's trains whose panes are
// panes, by handle. A pane without a run in its folder, read before a
// train started or ended, has none, so it's no train. The caller holds
// s.reviewMu.
func (s *Service) reviewerRuns(id string, panes []ReviewerState) ([]reviewerRunState, error) {
	states, err := s.trainStates(id, "")
	if err != nil {
		return nil, err
	}
	var out []reviewerRunState
	for _, st := range states {
		i := slices.IndexFunc(panes, func(r ReviewerState) bool { return r.Handle == st.Handle && r.Pane != "" })
		if i < 0 || st.Run == "" {
			continue
		}
		r := panes[i]
		target := ""
		if st.Agent == train.Reviewer {
			target = reviewTarget(st.Dir)
		}
		run := reviewerRunState{r: r, facts: train.ReviewerFacts{Pane: true, Exited: r.Exited}, handle: st.Handle,
			agent: st.Agent, target: target, outcome: readTrim(filepath.Join(st.Dir, "report.outcome")), run: st.Run}
		if b, err := os.ReadFile(filepath.Join(st.Dir, "report.md")); err == nil {
			run.facts.Report = string(b)
		}
		run.facts.Asking = asking(st.Dir)
		run.sess, run.sessErr = loadSession(st.Dir)
		out = append(out, run)
	}
	return out, nil
}

// reviewerTrains are track id's trains from its trains' runs, named from
// their records recs by handle.
func (s *Service) reviewerTrains(id string, runs []reviewerRunState, recs map[string]store.TrainRecord) []train.Train {
	var out []train.Train
	for _, run := range runs {
		if tr, ok := s.reviewerTrain(id, run); ok {
			rec := recs[tr.Handle]
			tr.Plugin, tr.Title = rec.DisplayName, rec.Title
			out = append(out, tr)
		}
	}
	return out
}

// reviewerTrain is the train of track id on run.
func (s *Service) reviewerTrain(id string, run reviewerRunState) (train.Train, bool) {
	f := run.facts
	// Claude asks for trust as it starts, before any report: a report
	// that quotes the question isn't one.
	if f.Pane && !f.Exited && f.Report == "" && run.sessErr == nil && run.sess.Engine == agents.Claude.ID {
		if screen, err := s.Reviewers.CaptureReviewer(run.r.Pane); err == nil {
			f.AsksTrust = claude.AsksTrust(screen)
		}
	}
	// Only the reviewer's: a plugin's train may use the MCP servers a
	// repo configures, and its user answers the question.
	if run.agent == train.Reviewer && f.Pane && !f.Exited && run.sessErr == nil && run.sess.Engine == agents.Cursor.ID {
		f.AsksApproval = s.declineMCP(run)
	}
	var (
		status, outcome track.Status
		ok              bool
	)
	if run.agent == train.Reviewer {
		status, outcome, ok = train.ReviewerStatus(f)
	} else {
		status, ok = pluginTrainStatus(f)
		outcome = pluginTrainOutcome(run.outcome)
	}
	if !ok {
		return train.Train{}, false
	}
	return train.Train{Track: id, Handle: run.handle, Agent: run.agent, Engine: engineName(run.sess),
		Target: run.target, Status: status, Outcome: outcome, Held: s.heldFrom(id, run.handle), Asking: f.Asking,
		ReadsRelay: run.sess.ReadsRelay}, true
}

func pluginTrainStatus(f train.ReviewerFacts) (track.Status, bool) {
	if !f.Pane {
		return track.Status{}, false
	}
	switch {
	case f.Exited && f.Report == "":
		return track.Exited, true
	case f.Report != "":
		return track.Done, true
	case f.AsksTrust:
		return track.ActionRequired, true
	}
	return track.Active, true
}

func pluginTrainOutcome(id string) track.Status {
	if id == "needs-input" {
		return track.ActionRequired
	}
	return train.StatusOf(id)
}

// declineGrace is how long Cursor's MCP approval question may stay on a
// reviewer's screen after Tracks declined it, while Cursor applies the
// answer, before it counts as waiting for someone.
const declineGrace = 5 * time.Second

// declineMCP answers "Continue without approval" once to Cursor's MCP
// approval question on run's reviewer screen: the reviewer reads and
// needs no server, and one the repo configures is a command from the
// code under review. It reports whether the question is still there
// after, or couldn't be answered, so the reviewer waits for someone.
func (s *Service) declineMCP(run reviewerRunState) bool {
	screen, err := s.Reviewers.CaptureReviewer(run.r.Pane)
	if err != nil || !cursor.AsksMCPApproval(screen) {
		return false
	}
	s.declinedMu.Lock()
	defer s.declinedMu.Unlock()
	if at, ok := s.declined[run.run]; ok {
		return s.now().Sub(at) >= declineGrace
	}
	if s.declined == nil {
		s.declined = map[string]time.Time{}
	}
	s.declined[run.run] = s.now()
	return s.Reviewers.KeyReviewer(run.r.Pane, cursor.DeclineMCPKey) != nil
}

// EndTrain ends track id's train handle and closes its pane, as its End
// train button does. It returns the track's name.
func (s *Service) EndTrain(ctx context.Context, id, handle string) (string, error) {
	t, err := s.Store.Track(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return "", Problem("That track is gone.")
	} else if err != nil {
		return "", err
	}
	trains, err := s.Trains(ctx, id)
	if err != nil {
		return t.Name, err
	}
	handles := make([]string, len(trains))
	for i, tr := range trains {
		handles[i] = tr.Handle
	}
	h, err := train.Resolve(handle, handles)
	if err != nil {
		return t.Name, Problem(fmt.Sprintf("%s: %v. tracks train list lists them.", t.Name, err))
	}
	return s.CloseReviewer(ctx, id, h)
}

// endSettledTrains ends the trains of every open track whose own pull
// requests just settled (all merged or closed, at least one), and
// retries any train deferred on an earlier poll because a question to
// it waited or it held messages for Collect messages. Trains started
// after the track's PRs already settled are left alone.
func (s *Service) endSettledTrains(ctx context.Context, settled []settledPR) error {
	if s.Reviewers == nil || s.HooksDir == "" {
		return nil
	}
	newly := map[string]bool{}
	for _, st := range settled {
		newly[st.id] = true
	}
	deferred := s.deferredTrains()
	if len(newly) == 0 && len(deferred) == 0 {
		return nil
	}
	open, err := s.Store.OpenTracks(ctx)
	if err != nil {
		return err
	}
	echo := &echoes{s: s}
	openByID := make(map[string]track.Track, len(open))
	for _, t := range open {
		openByID[t.ID] = t
	}
	for id := range deferred {
		if _, ok := openByID[id]; !ok {
			s.setDeferredTrains(id, nil)
		}
	}
	var errs []error
	for id, t := range openByID {
		if !newly[id] && len(deferred[id]) == 0 {
			continue
		}
		prs := ownPRs(ctx, echo, t)
		if !train.PRsSettled(prs) {
			s.setDeferredTrains(id, nil)
			continue
		}
		trains, err := s.Trains(ctx, id)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		var keep map[string]bool
		for _, tr := range trains {
			if !newly[id] && !deferred[id][tr.Handle] {
				continue
			}
			if train.EndOnSettled(tr, prs) {
				if _, err := s.EndTrain(ctx, id, tr.Handle); err != nil {
					errs = append(errs, err)
				}
				continue
			}
			if keep == nil {
				keep = map[string]bool{}
			}
			keep[tr.Handle] = true
		}
		s.setDeferredTrains(id, keep)
	}
	return errors.Join(errs...)
}

// deferredTrains returns a snapshot of trains deferred for ending on
// earlier polls, by track ID and handle.
func (s *Service) deferredTrains() map[string]map[string]bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.endingTrains) == 0 {
		return nil
	}
	out := make(map[string]map[string]bool, len(s.endingTrains))
	for id, handles := range s.endingTrains {
		cp := make(map[string]bool, len(handles))
		for h := range handles {
			cp[h] = true
		}
		out[id] = cp
	}
	return out
}

// setDeferredTrains records handles as the trains deferred for track id,
// clearing id when handles is empty.
func (s *Service) setDeferredTrains(id string, handles map[string]bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(handles) == 0 {
		delete(s.endingTrains, id)
		return
	}
	if s.endingTrains == nil {
		s.endingTrains = map[string]map[string]bool{}
	}
	s.endingTrains[id] = handles
}

// ownPRs are t's own pull requests, without attached PRs or its side tracks' echoes.
func ownPRs(ctx context.Context, echo *echoes, t track.Track) []track.PR {
	var out []track.PR
	for _, pr := range t.PRs {
		if !pr.Attached() && !echo.of(ctx, t.ID, pr.URL) {
			out = append(out, pr)
		}
	}
	return out
}

// dropReview removes track id's trains: their runs, reports and
// briefs, once their trains have gone with the track's window or the
// tmux server. Each says on the relay that it left, and why.
func (s *Service) dropReview(ctx context.Context, id, why string) error {
	if s.HooksDir == "" {
		return nil
	}
	s.reviewMu.Lock()
	defer s.reviewMu.Unlock()
	states, err := s.trainStates(id, "")
	if err != nil {
		return err
	}
	for _, st := range states {
		if err := s.leftNotice(ctx, id, st.Dir, why); err != nil {
			return err
		}
		if err := s.removeTrainFolder(ctx, st.Dir); err != nil {
			return err
		}
	}
	return nil
}

// engineName is the agent and model a reviewer session runs on, for
// people; "" when it isn't known.
func engineName(sess reviewSession) string {
	e, ok := agents.ByID(sess.Engine)
	if !ok {
		return ""
	}
	if sess.Model != "" {
		return e.Name + " (" + sess.Model + ")"
	}
	return e.Name
}
