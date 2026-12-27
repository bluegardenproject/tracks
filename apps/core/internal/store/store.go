// Package store persists Core's session identities, workspaces and observed exits.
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

//go:embed migrations/002_tracks.sql
var tracks string

//go:embed migrations/003_stations.sql
var stations string

//go:embed migrations/004_plugins.sql
var plugins string

//go:embed migrations/005_plugin_git.sql
var pluginGit string

//go:embed migrations/006_workflows.sql
var workflows string

//go:embed migrations/007_workflow_evidence.sql
var evidence string

//go:embed migrations/008_teams.sql
var teams string

type Registry struct {
	db *sql.DB
}

func Open(path string) (*Registry, error) {
	u := url.URL{Scheme: "file", Path: path, RawQuery: "_pragma=foreign_keys(1)"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema + "\n" + tracks + "\n" + stations + "\n" + plugins + "\n" + pluginGit + "\n" + workflows + "\n" + evidence + "\n" + teams); err != nil {
		db.Close()
		return nil, err
	}
	return &Registry{db}, nil
}

func (r *Registry) Close() error { return r.db.Close() }

func (r *Registry) Load() ([]protocol.Session, error) {
	rows, err := r.db.Query(`SELECT s.id, s.exit_code, c.station_id, c.model,
		coalesce(t.id,''), coalesce(t.name,''), coalesce(t.engine,''), coalesce(t.dir,''),
		coalesce(t.repo,''), coalesce(t.branch,''), coalesce(t.base,''),
		coalesce(p.main_id,''), coalesce(p.assignment,'')
		FROM sessions s JOIN session_context c ON c.session_id = s.id
		LEFT JOIN participants p ON p.session_id = s.id
		LEFT JOIN tracks t ON t.session_id = s.id ORDER BY s.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var sessions []protocol.Session
	for rows.Next() {
		var s protocol.Session
		var t protocol.Track
		if err := rows.Scan(&s.ID, &s.ExitCode, &s.StationID, &t.Model, &t.ID, &t.Name, &t.Engine, &t.Dir, &t.Repo, &t.Branch, &t.Base, &s.Main, &s.Assignment); err != nil {
			return nil, err
		}
		if t.ID != "" {
			s.Track = &t
		}
		sessions = append(sessions, s)
	}
	return sessions, rows.Err()
}

func (r *Registry) Add(id, stationID string, t *protocol.Track) error {
	return r.AddParticipant(protocol.Session{ID: id, StationID: stationID, Track: t}, "", nil)
}

func (r *Registry) AddParticipant(s protocol.Session, key string, ledger *protocol.Team) error {
	id, stationID, t := s.ID, s.StationID, s.Track
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("INSERT INTO sessions (id) VALUES (?)", id); err != nil {
		return err
	}
	model := ""
	if t != nil {
		model = t.Model
		if _, err := tx.Exec(`INSERT INTO tracks (id,session_id,name,engine,dir,repo,branch,base)
			VALUES (?,?,?,?,?,?,?,?)`, t.ID, id, t.Name, t.Engine, t.Dir, t.Repo, t.Branch, t.Base); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("INSERT INTO session_context(session_id,station_id,model) VALUES (?,?,?)", id, stationID, model); err != nil {
		return err
	}
	if key != "" {
		if err := addIdentity(tx, s, key, ledger); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *Registry) Exited(id string, code int) error {
	_, err := r.db.Exec("UPDATE sessions SET exit_code = ? WHERE id = ?", code, id)
	return err
}

func (r *Registry) Remove(id string) error {
	_, err := r.db.Exec("DELETE FROM sessions WHERE id = ?", id)
	return err
}
