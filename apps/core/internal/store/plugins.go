package store

import (
	"database/sql"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

func pluginSettings(tx *sql.Tx, s *protocol.Settings) error {
	rows, err := tx.Query(`SELECT p.name,p.version,p.digest,a.station_id FROM plugins p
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
		if err := rows.Scan(&p.Name, &p.Version, &p.Digest, &id); err != nil {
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
	return rows.Err()
}

func (r *Registry) PluginSources() (map[string][]byte, error) {
	rows, err := r.db.Query("SELECT name,manifest FROM plugins")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	sources := map[string][]byte{}
	for rows.Next() {
		var name string
		var data []byte
		if err := rows.Scan(&name, &data); err != nil {
			return nil, err
		}
		sources[name] = data
	}
	return sources, rows.Err()
}

func (r *Registry) InstallPlugin(p protocol.PluginRef, data []byte) error {
	_, err := r.db.Exec("INSERT INTO plugins(name,version,digest,manifest) VALUES (?,?,?,?)", p.Name, p.Version, p.Digest, data)
	return err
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
