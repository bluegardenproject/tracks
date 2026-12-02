package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// SetAgentToken makes hash the token of track id's agent, in place of
// the one before: a new session's token. ErrNotFound when there's no
// track id.
func (s *Store) SetAgentToken(ctx context.Context, id, hash string) error {
	return s.SetTrainToken(ctx, id, "", hash)
}

// SetTrainToken makes hash the token of holder ("" for the track's own
// agent, or a train's handle) on track id. ErrNotFound when there's no
// track id.
func (s *Store) SetTrainToken(ctx context.Context, id, holder, hash string) error {
	return s.updateTrack(ctx, id,
		"INSERT INTO agent_tokens (hash, track_id, holder, at) SELECT ?, id, ?, ? FROM tracks WHERE id = ? "+
			"ON CONFLICT (track_id, holder) DO UPDATE SET hash = excluded.hash, at = excluded.at",
		hash, holder, time.Now().UnixMilli(), id)
}

// DropTrainToken forgets the token of holder on track id.
func (s *Store) DropTrainToken(ctx context.Context, id, holder string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM agent_tokens WHERE track_id = ? AND holder = ?", id, holder)
	return err
}

// DropAgentTokens forgets the tokens of track id's agents.
func (s *Store) DropAgentTokens(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM agent_tokens WHERE track_id = ?", id)
	return err
}

// AgentToken is the track whose agent holds the token with hash;
// ErrNotFound for none.
func (s *Store) AgentToken(ctx context.Context, hash string) (string, error) {
	id, _, err := s.AgentIdentity(ctx, hash)
	return id, err
}

// AgentIdentity is the track and holder ("" for the track's own agent,
// or a train's handle) that holds the token with hash; ErrNotFound for
// none.
func (s *Store) AgentIdentity(ctx context.Context, hash string) (trackID, holder string, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT track_id, holder FROM agent_tokens WHERE hash = ?", hash).Scan(&trackID, &holder)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrNotFound
	}
	return trackID, holder, err
}
