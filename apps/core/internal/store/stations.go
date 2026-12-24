package store

import (
	"database/sql"
	"errors"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

func (r *Registry) Settings() (*protocol.Settings, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var s protocol.Settings
	if err := tx.QueryRow("SELECT engine, model FROM agent_defaults WHERE singleton=1").Scan(&s.Agent.Engine, &s.Agent.Model); err != nil {
		return nil, err
	}
	rows, err := tx.Query(`SELECT s.id, s.name, s.engine, s.model, r.path FROM stations s
		LEFT JOIN station_repositories r ON r.station_id=s.id
		ORDER BY s.id <> 'default', s.name, r.path`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var st protocol.Station
		var path sql.NullString
		if err := rows.Scan(&st.ID, &st.Name, &st.Agent.Engine, &st.Agent.Model, &path); err != nil {
			return nil, err
		}
		if st.Agent.Engine == "" {
			st.Agent, st.Inherited = s.Agent, true
		}
		if len(s.Stations) == 0 || s.Stations[len(s.Stations)-1].ID != st.ID {
			s.Stations = append(s.Stations, st)
		}
		if path.Valid {
			last := &s.Stations[len(s.Stations)-1]
			last.Repositories = append(last.Repositories, path.String)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	paths, err := tx.Query("SELECT path FROM repositories ORDER BY path")
	if err != nil {
		return nil, err
	}
	defer paths.Close()
	for paths.Next() {
		var path string
		if err := paths.Scan(&path); err != nil {
			return nil, err
		}
		s.Repositories = append(s.Repositories, path)
	}
	if err := paths.Err(); err != nil {
		return nil, err
	}
	if err := pluginSettings(tx, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *Registry) CreateStation(id, name string) error {
	res, err := r.db.Exec("INSERT INTO stations(id,name) VALUES (?,?) ON CONFLICT(name) DO NOTHING", id, name)
	return changed(res, err, "Station name already in use")
}

func (r *Registry) RenameStation(id, name string) error {
	res, err := r.db.Exec("UPDATE stations SET name=? WHERE id=? AND NOT EXISTS (SELECT 1 FROM stations WHERE name=? AND id<>?)", name, id, name, id)
	return changed(res, err, "unknown Station or name already in use")
}

func (r *Registry) RemoveStation(id string) error {
	res, err := r.db.Exec(`DELETE FROM stations WHERE id=? AND id<>'default'
		AND NOT EXISTS (SELECT 1 FROM session_context WHERE station_id=?)
		AND NOT EXISTS (SELECT 1 FROM workflow_runs WHERE station_id=?)`, id, id, id)
	return changed(res, err, "only an empty, non-default Station can be removed")
}

func (r *Registry) SetAgent(id string, agent protocol.Agent) error {
	if id == "" {
		_, err := r.db.Exec("UPDATE agent_defaults SET engine=?, model=? WHERE singleton=1", agent.Engine, agent.Model)
		return err
	}
	res, err := r.db.Exec("UPDATE stations SET engine=?, model=? WHERE id=?", agent.Engine, agent.Model, id)
	return changed(res, err, "unknown Station")
}

func (r *Registry) RegisterRepository(id, path string) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("INSERT INTO repositories(path) VALUES (?) ON CONFLICT DO NOTHING", path); err != nil {
		return err
	}
	if _, err := tx.Exec("INSERT INTO station_repositories(station_id,path) VALUES (?,?) ON CONFLICT DO NOTHING", id, path); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Registry) UnassignRepository(id, path string) error {
	res, err := r.db.Exec("DELETE FROM station_repositories WHERE station_id=? AND path=?", id, path)
	return changed(res, err, "repository isn't assigned to this Station")
}

func (r *Registry) ForgetRepository(path string) error {
	res, err := r.db.Exec(`DELETE FROM repositories WHERE path=?
		AND NOT EXISTS (SELECT 1 FROM station_repositories WHERE path=?)`, path, path)
	return changed(res, err, "unassign this repository from all Stations first")
}

func changed(res sql.Result, err error, missing string) error {
	if err != nil {
		return err
	}
	count, err := res.RowsAffected()
	if err == nil && count == 0 {
		return errors.New(missing)
	}
	return err
}
