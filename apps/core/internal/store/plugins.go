package store

import (
	"database/sql"

	"github.com/bluegardenproject/tracks/apps/core/internal/plugin"
	"github.com/bluegardenproject/tracks/packages/protocol"
)

func pluginSettings(tx *sql.Tx, s *protocol.Settings) error {
	rows, err := tx.Query(`SELECT p.name,p.version,p.digest,coalesce(g.source,''),coalesce(g.revision,''),a.station_id FROM plugins p
		LEFT JOIN plugin_git g ON g.name=p.name
		LEFT JOIN station_plugins a ON a.name=p.name ORDER BY p.name,a.station_id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	stations := make(map[string]*protocol.Station, len(s.Stations))
	for i := range s.Stations {
		stations[s.Stations[i].ID] = &s.Stations[i]
	}
	for rows.Next() {
		var p protocol.PluginRef
		var id sql.NullString
		if err := rows.Scan(&p.Name, &p.Version, &p.Digest, &p.Git, &p.Commit, &id); err != nil {
			return err
		}
		if len(s.Plugins) == 0 || s.Plugins[len(s.Plugins)-1].Name != p.Name {
			s.Plugins = append(s.Plugins, p)
		}
		if id.Valid {
			st := stations[id.String]
			st.Plugins = append(st.Plugins, p.Name)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return actionSettings(tx, stations)
}

func (r *Registry) PluginSources() (map[string]plugin.Source, error) {
	rows, err := r.db.Query(`SELECT p.name,p.manifest,coalesce(g.source,''),coalesce(g.revision,'')
		FROM plugins p LEFT JOIN plugin_git g ON g.name=p.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	sources := map[string]plugin.Source{}
	for rows.Next() {
		var name string
		var src plugin.Source
		if err := rows.Scan(&name, &src.Data, &src.Git, &src.Commit); err != nil {
			return nil, err
		}
		sources[name] = src
	}
	return sources, rows.Err()
}

func (r *Registry) InstallPlugin(p plugin.Snapshot, previous string) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if previous == "" {
		_, err = tx.Exec("INSERT INTO plugins(name,version,digest,manifest) VALUES (?,?,?,?)", p.Name, p.Version, p.Digest, p.Source)
	} else {
		res, e := tx.Exec(`UPDATE plugins SET version=?,digest=?,manifest=? WHERE name=? AND digest=?
			AND NOT EXISTS (SELECT 1 FROM station_plugins WHERE name=?)`, p.Version, p.Digest, p.Source, p.Name, previous, p.Name)
		err = changed(res, e, "disable this plugin in all Stations and inspect the current version before updating")
	}
	if err != nil {
		return err
	}
	if p.Git != "" {
		if _, err := tx.Exec(`INSERT INTO plugin_git(name,source,revision) VALUES (?,?,?)
			ON CONFLICT(name) DO UPDATE SET source=excluded.source,revision=excluded.revision`, p.Name, p.Git, p.Commit); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *Registry) RemovePlugin(name string) error {
	res, err := r.db.Exec(`DELETE FROM plugins WHERE name=? AND NOT EXISTS
		(SELECT 1 FROM station_plugins WHERE name=?)`, name, name)
	return changed(res, err, "disable this plugin in all Stations before removing it")
}

func (r *Registry) SetPlugin(station, name string, enabled bool) error {
	if enabled {
		_, err := r.db.Exec("INSERT INTO station_plugins(station_id,name) VALUES (?,?) ON CONFLICT DO NOTHING", station, name)
		return err
	}
	_, err := r.db.Exec("DELETE FROM station_plugins WHERE station_id=? AND name=?", station, name)
	return err
}
