package store

import (
	"context"
	"time"
)

// TrainRecord is a plugin train a track started, kept after it ends.
type TrainRecord struct {
	Track, Handle, Kind string
	// Title is what the track called it, "" for none; DisplayName the
	// plugin's display name when it started.
	Title, DisplayName string
	At                 time.Time
}

// AddTrain records r. ErrNotFound when there's no track r.Track.
func (s *Store) AddTrain(ctx context.Context, r TrainRecord) error {
	return s.updateTrack(ctx, r.Track,
		"INSERT INTO trains (track_id, handle, kind, title, display_name, at) SELECT id, ?, ?, ?, ?, ? FROM tracks WHERE id = ?",
		r.Handle, r.Kind, r.Title, r.DisplayName, r.At.UnixMilli(), r.Track)
}

// DropTrain forgets track id's train handle: one that never started.
func (s *Store) DropTrain(ctx context.Context, id, handle string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM trains WHERE track_id = ? AND handle = ?", id, handle)
	return err
}

// Trains are the plugin trains track id ever started, oldest first,
// ended ones too.
func (s *Store) Trains(ctx context.Context, id string) ([]TrainRecord, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT track_id, handle, kind, title, display_name, at FROM trains WHERE track_id = ? ORDER BY at, handle", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TrainRecord
	for rows.Next() {
		var r TrainRecord
		var at int64
		if err := rows.Scan(&r.Track, &r.Handle, &r.Kind, &r.Title, &r.DisplayName, &at); err != nil {
			return nil, err
		}
		r.At = time.UnixMilli(at).UTC()
		out = append(out, r)
	}
	return out, rows.Err()
}
