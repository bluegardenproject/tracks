package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/bluegardenproject/tracks/internal/mergeplan"
)

// AddMergePlan stores p and its items in order and returns p with its ID.
func (s *Store) AddMergePlan(ctx context.Context, p mergeplan.Plan) (mergeplan.Plan, error) {
	if p.CreatedAt.IsZero() {
		p.CreatedAt = time.Now()
	}
	if p.UpdatedAt.IsZero() {
		p.UpdatedAt = p.CreatedAt
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return mergeplan.Plan{}, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx,
		"INSERT INTO merge_plans (track_id, state, decision_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?)",
		p.Track, string(p.State), p.DecisionID, p.CreatedAt.UnixMilli(), p.UpdatedAt.UnixMilli())
	if err != nil {
		return mergeplan.Plan{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return mergeplan.Plan{}, err
	}
	p.ID = id
	for i, it := range p.Items {
		it.Position = i
		p.Items[i].Position = i
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO merge_plan_items (plan_id, position, url, repo, number, head_branch, sha, pending_sha, state, reason) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
			id, i, it.URL, it.Repo, it.Number, it.HeadBranch, it.SHA, it.PendingSHA, string(it.State), it.Reason); err != nil {
			return mergeplan.Plan{}, err
		}
	}
	return p, tx.Commit()
}

// MergePlan returns merge plan id with its items in order; ErrNotFound
// when none exists.
func (s *Store) MergePlan(ctx context.Context, id int64) (mergeplan.Plan, error) {
	p, err := scanMergePlan(s.db.QueryRowContext(ctx,
		"SELECT id, track_id, state, decision_id, created_at, updated_at FROM merge_plans WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return mergeplan.Plan{}, ErrNotFound
	}
	if err != nil {
		return mergeplan.Plan{}, err
	}
	p.Items, err = s.mergePlanItems(ctx, p.ID)
	return p, err
}

// MergePlanByDecision returns the merge plan whose current open
// decision is decisionID; ErrNotFound when none exists.
func (s *Store) MergePlanByDecision(ctx context.Context, decisionID int64) (mergeplan.Plan, error) {
	if decisionID == 0 {
		return mergeplan.Plan{}, ErrNotFound
	}
	p, err := scanMergePlan(s.db.QueryRowContext(ctx,
		"SELECT id, track_id, state, decision_id, created_at, updated_at FROM merge_plans WHERE decision_id = ?", decisionID))
	if errors.Is(err, sql.ErrNoRows) {
		return mergeplan.Plan{}, ErrNotFound
	}
	if err != nil {
		return mergeplan.Plan{}, err
	}
	p.Items, err = s.mergePlanItems(ctx, p.ID)
	return p, err
}

// TrackMergePlans returns trackID's merge plans, oldest first.
func (s *Store) TrackMergePlans(ctx context.Context, trackID string) ([]mergeplan.Plan, error) {
	return s.mergePlans(ctx,
		"SELECT id, track_id, state, decision_id, created_at, updated_at FROM merge_plans WHERE track_id = ? ORDER BY id",
		trackID)
}

// ActiveMergePlans returns every track's active merge plans (pending,
// approved, paused or stopped), oldest first.
func (s *Store) ActiveMergePlans(ctx context.Context) ([]mergeplan.Plan, error) {
	return s.mergePlans(ctx,
		"SELECT id, track_id, state, decision_id, created_at, updated_at FROM merge_plans WHERE state IN (?, ?, ?, ?) ORDER BY id",
		string(mergeplan.Pending), string(mergeplan.Approved), string(mergeplan.Paused), string(mergeplan.Stopped))
}

// SaveMergePlan persists p's state, decision_id, updated_at and its
// items' sha, pending_sha, state and reason.
func (s *Store) SaveMergePlan(ctx context.Context, p mergeplan.Plan) error {
	if p.UpdatedAt.IsZero() {
		p.UpdatedAt = time.Now()
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx,
		"UPDATE merge_plans SET state = ?, decision_id = ?, updated_at = ? WHERE id = ?",
		string(p.State), p.DecisionID, p.UpdatedAt.UnixMilli(), p.ID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	for i, it := range p.Items {
		if _, err := tx.ExecContext(ctx,
			"UPDATE merge_plan_items SET sha = ?, pending_sha = ?, state = ?, reason = ? WHERE plan_id = ? AND position = ?",
			it.SHA, it.PendingSHA, string(it.State), it.Reason, p.ID, i); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// CancelTrackMergePlans cancels trackID's active merge plans at at, as
// its track ends, and counts them.
func (s *Store) CancelTrackMergePlans(ctx context.Context, trackID string, at time.Time) (int, error) {
	res, err := s.db.ExecContext(ctx,
		"UPDATE merge_plans SET state = ?, decision_id = 0, updated_at = ? WHERE track_id = ? AND state IN (?, ?, ?, ?)",
		string(mergeplan.Cancelled), at.UnixMilli(), trackID,
		string(mergeplan.Pending), string(mergeplan.Approved), string(mergeplan.Paused), string(mergeplan.Stopped))
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

func (s *Store) mergePlans(ctx context.Context, q string, args ...any) ([]mergeplan.Plan, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	var plans []mergeplan.Plan
	for rows.Next() {
		p, err := scanMergePlan(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		plans = append(plans, p)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for i := range plans {
		items, err := s.mergePlanItems(ctx, plans[i].ID)
		if err != nil {
			return nil, err
		}
		plans[i].Items = items
	}
	return plans, nil
}

func (s *Store) mergePlanItems(ctx context.Context, planID int64) ([]mergeplan.Item, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT position, url, repo, number, head_branch, sha, pending_sha, state, reason FROM merge_plan_items WHERE plan_id = ? ORDER BY position",
		planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []mergeplan.Item
	for rows.Next() {
		var it mergeplan.Item
		var st string
		if err := rows.Scan(&it.Position, &it.URL, &it.Repo, &it.Number, &it.HeadBranch, &it.SHA, &it.PendingSHA, &st, &it.Reason); err != nil {
			return nil, err
		}
		it.State = mergeplan.ItemState(st)
		items = append(items, it)
	}
	return items, rows.Err()
}

func scanMergePlan(row interface{ Scan(...any) error }) (mergeplan.Plan, error) {
	var p mergeplan.Plan
	var st string
	var created, updated int64
	if err := row.Scan(&p.ID, &p.Track, &st, &p.DecisionID, &created, &updated); err != nil {
		return mergeplan.Plan{}, err
	}
	p.State = mergeplan.State(st)
	p.CreatedAt = time.UnixMilli(created)
	p.UpdatedAt = time.UnixMilli(updated)
	return p, nil
}
