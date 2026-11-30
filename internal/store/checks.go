package store

import (
	"context"
	"database/sql"
)

// Check is a named command of a repo that says whether a change is
// good; package check has its rules.
type Check struct {
	Name    string
	Command string
}

// checks returns the checks matching where, by repo and in their order.
func (s *Store) checks(ctx context.Context, where string, args ...any) (map[int64][]Check, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT repo_id, name, command FROM repo_checks "+where+" ORDER BY repo_id, position", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]Check{}
	for rows.Next() {
		var id int64
		var c Check
		if err := rows.Scan(&id, &c.Name, &c.Command); err != nil {
			return nil, err
		}
		out[id] = append(out[id], c)
	}
	return out, rows.Err()
}

// putChecks replaces the repo's checks with checks.
func putChecks(ctx context.Context, tx *sql.Tx, repo int64, checks []Check) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM repo_checks WHERE repo_id = ?", repo); err != nil {
		return err
	}
	for i, c := range checks {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO repo_checks (repo_id, position, name, command) VALUES (?, ?, ?, ?)",
			repo, i, c.Name, c.Command); err != nil {
			return err
		}
	}
	return nil
}
