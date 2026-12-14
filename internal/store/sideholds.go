package store

import "context"

// SideHold is a pull request of side track Track that settled and that
// Tracks still has a decision to make about.
type SideHold struct {
	Track, URL string
	// Told says the main track heard that the PR settled; Dead, that it
	// merged into a branch that had landed, which keeps the side track
	// open until it ends.
	Told, Dead bool
}

// AddSideHold records that side track id waits on its PR at url,
// settled. Told stays set once it is: a PR already announced isn't
// announced again. ErrNotFound when there's no track id.
func (s *Store) AddSideHold(ctx context.Context, h SideHold) error {
	return s.updateTrack(ctx, h.Track,
		"INSERT INTO side_holds (track_id, url, told, dead) SELECT id, ?, ?, ? FROM tracks WHERE id = ? "+
			"ON CONFLICT (track_id, url) DO UPDATE SET told = MAX(told, excluded.told), dead = MAX(dead, excluded.dead)",
		h.URL, h.Told, h.Dead, h.Track)
}

// DropSideHold forgets track id's hold on its PR at url.
func (s *Store) DropSideHold(ctx context.Context, id, url string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM side_holds WHERE track_id = ? AND url = ?", id, url)
	return err
}

// SideHolds are the holds of every side track, by track and link.
func (s *Store) SideHolds(ctx context.Context) ([]SideHold, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT track_id, url, told, dead FROM side_holds ORDER BY track_id, url")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SideHold
	for rows.Next() {
		var h SideHold
		if err := rows.Scan(&h.Track, &h.URL, &h.Told, &h.Dead); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
