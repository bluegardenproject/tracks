// Package store persists Core's session identities and observed exits.
// Neither command arguments nor terminal contents belong in the registry.
package store

import (
	"database/sql"
	_ "embed"
	"net/url"

	"github.com/bluegardenproject/tracks/packages/protocol"
	_ "modernc.org/sqlite"
)

//go:embed migrations/001_sessions.sql
var schema string

type Registry struct {
	db *sql.DB
}

func Open(path string) (*Registry, error) {
	u := url.URL{Scheme: "file", Path: path}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return &Registry{db}, nil
}

func (r *Registry) Close() error { return r.db.Close() }

func (r *Registry) Load() ([]protocol.Session, error) {
	rows, err := r.db.Query("SELECT id, exit_code FROM sessions ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var sessions []protocol.Session
	for rows.Next() {
		var s protocol.Session
		if err := rows.Scan(&s.ID, &s.ExitCode); err != nil {
			return nil, err
		}
		sessions = append(sessions, s)
	}
	return sessions, rows.Err()
}

func (r *Registry) Add(id string) error {
	_, err := r.db.Exec("INSERT INTO sessions (id) VALUES (?)", id)
	return err
}

func (r *Registry) Exited(id string, code int) error {
	_, err := r.db.Exec("UPDATE sessions SET exit_code = ? WHERE id = ?", code, id)
	return err
}

func (r *Registry) Remove(id string) error {
	_, err := r.db.Exec("DELETE FROM sessions WHERE id = ?", id)
	return err
}
