package tracks

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/bluegardenproject/tracks/internal/decision"
	"github.com/bluegardenproject/tracks/internal/relay"
	"github.com/bluegardenproject/tracks/internal/settings"
	"github.com/bluegardenproject/tracks/internal/store"
	"github.com/bluegardenproject/tracks/internal/track"
)

// Decide opens a decision for track id's agent, a main track's or a
// plain Work track's: it waits for the user in the Relay Station, and
// their answer comes back as a relay message from @user.
func (s *Service) Decide(ctx context.Context, id string, r decision.Request) (decision.Decision, error) {
	t, err := s.relayTrack(ctx, id)
	if err != nil {
		return decision.Decision{}, err
	}
	if err := decision.CheckAsker(t); err != nil {
		return decision.Decision{}, sentence(err)
	}
	return s.openDecision(ctx, t, decision.AgentAsker, "", r)
}

// OpenDecision opens a decision of Tracks' own on track id, any kind of
// track: topic names the part of Tracks that asks, and Answered hears
// the user's answer, as no agent does.
func (s *Service) OpenDecision(ctx context.Context, id, topic string, r decision.Request) (decision.Decision, error) {
	t, err := s.relayTrack(ctx, id)
	if err != nil {
		return decision.Decision{}, err
	}
	return s.openDecision(ctx, t, decision.TracksAsker, topic, r)
}

func (s *Service) openDecision(ctx context.Context, t track.Track, asker, topic string, r decision.Request) (decision.Decision, error) {
	if !t.Open() {
		return decision.Decision{}, Problem("The track has ended: nothing would close the decision.")
	}
	if err := r.Check(); err != nil {
		return decision.Decision{}, sentence(err)
	}
	r = r.Clean()
	_, refs, err := relay.Fields{Refs: r.Refs}.Resolve(prRepo(t))
	if err != nil {
		return decision.Decision{}, sentence(err)
	}
	d, err := s.Store.AddDecision(ctx, decision.Decision{Track: t.ID, Asker: asker, Topic: topic, Question: r.Question,
		Body: r.Body, Refs: refs, Options: r.Options, At: s.now()})
	if err != nil {
		return decision.Decision{}, err
	}
	s.notify(decisionNotice(t, d, false))
	return d, nil
}

// WithdrawDecision takes back decision number, which track id's agent
// asked: the user answered it in the chat, say.
func (s *Service) WithdrawDecision(ctx context.Context, id string, number int64) error {
	d, err := s.trackDecision(ctx, id, number)
	if err != nil {
		return err
	}
	if err := decision.CheckWithdraw(d, decision.AgentAsker); err != nil {
		return sentence(err)
	}
	if err := s.Store.WithdrawDecision(ctx, number, s.now()); errors.Is(err, store.ErrSettled) {
		return Problem(fmt.Sprintf("Decision #%d isn't open any more.", number))
	} else if err != nil {
		return err
	}
	return nil
}

// Decisions are track id's open decisions, oldest first: the Relay
// Station's inbox.
func (s *Service) Decisions(ctx context.Context, id string) ([]decision.Decision, error) {
	return s.Store.TrackDecisions(ctx, id, true)
}

// AnswerDecision records a, the user's answer to decision number of
// track id, and brings it to its asker: an agent as a relay message from
// @user, which wakes it; Tracks through Answered. Only the user's UI may
// call it: the daemon checks its caller first (decision.CheckCaller).
func (s *Service) AnswerDecision(ctx context.Context, id string, number int64, a decision.Answer) (decision.Decision, error) {
	d, err := s.trackDecision(ctx, id, number)
	if err != nil {
		return decision.Decision{}, err
	}
	a.Reply = strings.TrimSpace(a.Reply)
	if err := decision.CheckAnswer(d, a); err != nil {
		return decision.Decision{}, sentence(err)
	}
	var msg *relay.Message
	if d.Asker == decision.AgentAsker {
		msg = &relay.Message{From: relay.UserHandle, To: relay.TrackHandle, Kind: relay.Answer, Body: decision.AnswerBody(d, a)}
	}
	d, err = s.Store.AnswerDecision(ctx, number, a, msg, s.now())
	if errors.Is(err, store.ErrSettled) {
		return decision.Decision{}, Problem(fmt.Sprintf("Decision #%d isn't open any more.", number))
	} else if err != nil {
		return decision.Decision{}, err
	}
	if d.Asker == decision.TracksAsker && s.Answered != nil {
		s.Answered(context.WithoutCancel(ctx), d)
	}
	return d, nil
}

// trackDecision is decision number, which must be track id's.
func (s *Service) trackDecision(ctx context.Context, id string, number int64) (decision.Decision, error) {
	d, err := s.Store.Decision(ctx, number)
	if errors.Is(err, store.ErrNotFound) || err == nil && d.Track != id {
		return decision.Decision{}, Problem(fmt.Sprintf("This track has no decision #%d.", number))
	}
	return d, err
}

// RemindDecisions tells the user once more of each decision still open
// an hour after it opened, once: the times are stored, so a restart of
// the daemon neither repeats a reminder nor loses one.
func (s *Service) RemindDecisions(ctx context.Context) error {
	open, err := s.Store.OpenDecisions(ctx)
	if err != nil {
		return err
	}
	now := s.now()
	for _, d := range open {
		if !decision.ReminderDue(d, now) {
			continue
		}
		// A track whose window is closed, as Tracks reopens it, keeps
		// its one reminder for when it's back.
		t, err := s.Store.Track(ctx, d.Track)
		if errors.Is(err, store.ErrNotFound) || err == nil && !t.Open() {
			continue
		} else if err != nil {
			return err
		}
		first, err := s.Store.MarkReminded(ctx, d.ID, now)
		if err != nil {
			return err
		}
		if first {
			s.notify(decisionNotice(t, d, true))
		}
	}
	return nil
}

// WaitingDecisions is the line on the decisions of track id waiting for
// the user, for its agent after a restart; "" for none.
func (s *Service) WaitingDecisions(ctx context.Context, id string) (string, error) {
	open, err := s.Store.TrackDecisions(ctx, id, true)
	if err != nil {
		return "", err
	}
	return decision.Summary(decision.Waiting(open)), nil
}

// decisionCounts are the open decisions of each track, by its ID.
func (s *Service) decisionCounts(ctx context.Context) (map[string]int, error) {
	open, err := s.Store.OpenDecisions(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]int{}
	for _, d := range open {
		out[d.Track]++
	}
	return out, nil
}

// decisionNotice is the notice that track t asks the user to decide d,
// or still waits for them to: told whatever the window, as the decision
// shows in the Relay Station, not in the agent's chat.
func decisionNotice(t track.Track, d decision.Decision, reminder bool) (Notice, bool) {
	title := "Tracks: " + t.Name + " asks you to decide"
	if reminder {
		title = "Tracks: " + t.Name + " still waits for your decision"
	}
	q := d.Question
	if r := []rune(q); len(r) > 120 {
		q = string(r[:119]) + "…"
	}
	return Notice{Track: t.ID, Name: t.Name, Event: settings.NotifyDecision, Title: title, Body: q, Inbox: true}, true
}

// sentence is err as a Problem: its first letter up, a full stop after.
func sentence(err error) Problem {
	msg := err.Error()
	r, n := utf8.DecodeRuneInString(msg)
	msg = string(unicode.ToUpper(r)) + msg[n:]
	if !strings.HasSuffix(msg, ".") {
		msg += "."
	}
	return Problem(msg)
}
