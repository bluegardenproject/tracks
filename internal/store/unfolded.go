package store

import (
	"context"
)

// Unfolded are the IDs of the main tracks whose side tracks Station
// shows unfolded.
func (s *Store) Unfolded(ctx context.Context) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT track_id FROM station_unfolded")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// SetUnfolded keeps track id's side tracks unfolded in Station, or
// folded again, the default. Unfolding a track that doesn't exist is
// ErrNotFound; folding one is a no-op.
func (s *Store) SetUnfolded(ctx context.Context, id string, unfolded bool) error {
	if !unfolded {
		_, err := s.db.ExecContext(ctx, "DELETE FROM station_unfolded WHERE track_id = ?", id)
		return err
	}
	_, err := s.db.ExecContext(ctx, "INSERT INTO station_unfolded (track_id) VALUES (?) ON CONFLICT (track_id) DO NOTHING", id)
	if IsForeignKey(err) {
		return ErrNotFound
	}
	return err
}
