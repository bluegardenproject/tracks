package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/bluegardenproject/tracks/internal/decision"
	"github.com/bluegardenproject/tracks/internal/relay"
)

// ErrSettled means a decision isn't open any more: answered, withdrawn
// or closed meanwhile.
var ErrSettled = errors.New("the decision isn't open any more")

// AddDecision adds d, open, and returns it with its ID and time.
func (s *Store) AddDecision(ctx context.Context, d decision.Decision) (decision.Decision, error) {
	if d.At.IsZero() {
		d.At = time.Now()
	}
	d.State = decision.Open
	refs, err := jsonOrEmpty(d.Refs, d.Refs.Empty())
	if err != nil {
		return decision.Decision{}, err
	}
	options, err := jsonOrEmpty(d.Options, len(d.Options) == 0)
	if err != nil {
		return decision.Decision{}, err
	}
	res, err := s.db.ExecContext(ctx,
		"INSERT INTO decisions (track_id, asker, topic, question, body, refs, options, state, at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		d.Track, d.Asker, d.Topic, d.Question, d.Body, refs, options, string(d.State), d.At.UnixMilli())
	if err != nil {
		return decision.Decision{}, err
	}
	d.ID, err = res.LastInsertId()
	return d, err
}

func jsonOrEmpty(v any, empty bool) (string, error) {
	if empty {
		return "", nil
	}
	b, err := json.Marshal(v)
	return string(b), err
}

// Decision is decision id; ErrNotFound when there's none such.
func (s *Store) Decision(ctx context.Context, id int64) (decision.Decision, error) {
	d, err := scanDecision(s.db.QueryRowContext(ctx, "SELECT "+decisionColumns+" FROM decisions WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return decision.Decision{}, ErrNotFound
	}
	return d, err
}

// TrackDecisions are track id's decisions, oldest first: every one, or
// the open ones alone.
func (s *Store) TrackDecisions(ctx context.Context, id string, openOnly bool) ([]decision.Decision, error) {
	q := "SELECT " + decisionColumns + " FROM decisions WHERE track_id = ?"
	args := []any{id}
	if openOnly {
		q += " AND state = ?"
		args = append(args, string(decision.Open))
	}
	return s.decisions(ctx, q+" ORDER BY id", args...)
}

// OpenDecisions are every track's open decisions, oldest first.
func (s *Store) OpenDecisions(ctx context.Context) ([]decision.Decision, error) {
	return s.decisions(ctx, "SELECT "+decisionColumns+" FROM decisions WHERE state = ? ORDER BY id", string(decision.Open))
}

func (s *Store) decisions(ctx context.Context, q string, args ...any) ([]decision.Decision, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []decision.Decision
	for rows.Next() {
		d, err := scanDecision(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// AnswerDecision records a as decision id's answer at at and, when msg
// isn't nil, adds msg to the decision's track's relay, both or neither:
// the decision returned names msg's ID. ErrSettled when it isn't open.
func (s *Store) AnswerDecision(ctx context.Context, id int64, a decision.Answer, msg *relay.Message, at time.Time) (decision.Decision, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return decision.Decision{}, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx,
		"UPDATE decisions SET state = ?, answer = ?, reply = ?, settled_at = ? WHERE id = ? AND state = ?",
		string(decision.Answered), a.Option, a.Reply, at.UnixMilli(), id, string(decision.Open))
	if err != nil {
		return decision.Decision{}, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return decision.Decision{}, cmpErr(err, ErrSettled)
	}
	if msg != nil {
		var trackID string
		if err := tx.QueryRowContext(ctx, "SELECT track_id FROM decisions WHERE id = ?", id).Scan(&trackID); err != nil {
			return decision.Decision{}, err
		}
		res, err := tx.ExecContext(ctx,
			"INSERT INTO relay_messages (track_id, sender, recipient, kind, body, at, outcome, refs) VALUES (?, ?, ?, ?, ?, ?, '', '')",
			trackID, msg.From, msg.To, string(msg.Kind), msg.Body, at.UnixMilli())
		if err != nil {
			return decision.Decision{}, err
		}
		mid, err := res.LastInsertId()
		if err != nil {
			return decision.Decision{}, err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE decisions SET message = ? WHERE id = ?", mid, id); err != nil {
			return decision.Decision{}, err
		}
	}
	d, err := scanDecision(tx.QueryRowContext(ctx, "SELECT "+decisionColumns+" FROM decisions WHERE id = ?", id))
	if err != nil {
		return decision.Decision{}, err
	}
	return d, tx.Commit()
}

func cmpErr(err, otherwise error) error {
	if err != nil {
		return err
	}
	return otherwise
}

// WithdrawDecision withdraws decision id at at. ErrSettled when it
// isn't open.
func (s *Store) WithdrawDecision(ctx context.Context, id int64, at time.Time) error {
	res, err := s.db.ExecContext(ctx, "UPDATE decisions SET state = ?, settled_at = ? WHERE id = ? AND state = ?",
		string(decision.Withdrawn), at.UnixMilli(), id, string(decision.Open))
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return ErrSettled
	}
	return err
}

// CloseDecisions closes track id's open decisions at at, as its track
// ends, and counts them.
func (s *Store) CloseDecisions(ctx context.Context, id string, at time.Time) (int, error) {
	res, err := s.db.ExecContext(ctx, "UPDATE decisions SET state = ?, settled_at = ? WHERE track_id = ? AND state = ?",
		string(decision.Closed), at.UnixMilli(), id, string(decision.Open))
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// MarkReminded records that decision id's reminder went at at, and
// reports whether it's the first time: a reminder goes once.
func (s *Store) MarkReminded(ctx context.Context, id int64, at time.Time) (bool, error) {
	res, err := s.db.ExecContext(ctx, "UPDATE decisions SET reminded_at = ? WHERE id = ? AND reminded_at = 0 AND state = ?",
		at.UnixMilli(), id, string(decision.Open))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

const decisionColumns = "id, track_id, asker, topic, question, body, refs, options, state, answer, reply, message, at, reminded_at, settled_at"

func scanDecision(row interface{ Scan(...any) error }) (decision.Decision, error) {
	var d decision.Decision
	var refs, options, state string
	var at, reminded, settled int64
	if err := row.Scan(&d.ID, &d.Track, &d.Asker, &d.Topic, &d.Question, &d.Body, &refs, &options, &state,
		&d.Answer, &d.Reply, &d.Message, &at, &reminded, &settled); err != nil {
		return decision.Decision{}, err
	}
	d.State, d.At = decision.State(state), time.UnixMilli(at)
	if reminded != 0 {
		d.RemindedAt = time.UnixMilli(reminded)
	}
	if settled != 0 {
		d.SettledAt = time.UnixMilli(settled)
	}
	if refs != "" {
		if err := json.Unmarshal([]byte(refs), &d.Refs); err != nil {
			return decision.Decision{}, fmt.Errorf("decision %d's refs: %w", d.ID, err)
		}
	}
	if options != "" {
		if err := json.Unmarshal([]byte(options), &d.Options); err != nil {
			return decision.Decision{}, fmt.Errorf("decision %d's options: %w", d.ID, err)
		}
	}
	return d, nil
}
