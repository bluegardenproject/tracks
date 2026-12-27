package store

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

// Commit the assignment's session and identity together, before any process
// can start. Only a verifier for the per-session key survives in the registry.
func addIdentity(tx *sql.Tx, s protocol.Session, key string, ledger *protocol.Team) error {
	hash := sha256.Sum256([]byte(key))
	if ledger == nil {
		_, err := tx.Exec(`INSERT INTO participants(session_id,key_hash) VALUES (?,?)`, s.ID, hash[:])
		return err
	}
	data, err := json.Marshal(ledger)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO participants(session_id,key_hash,main_id,assignment) VALUES (?,?,?,?)`,
		s.ID, hash[:], ledger.Main, s.Assignment); err != nil {
		return err
	}
	_, err = tx.Exec(`UPDATE teams SET ledger=? WHERE main_id=?`, data, ledger.Main)
	return err
}

func (r *Registry) Participant(main, key string) (string, string, error) {
	var id, sender string
	hash := sha256.Sum256([]byte(key))
	err := r.db.QueryRow(`SELECT session_id, coalesce(assignment,'main') FROM participants
		WHERE key_hash=? AND coalesce(main_id,session_id)=?`, hash[:], main).Scan(&id, &sender)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", errors.New("unknown participant for this Main Track")
	}
	return id, sender, err
}

func (r *Registry) EnableTeam(t *protocol.Team) error {
	data, err := json.Marshal(t)
	if err != nil {
		return err
	}
	res, err := r.db.Exec(`INSERT INTO teams(main_id,ledger,decisions)
		SELECT session_id,?,0 FROM participants WHERE session_id=? AND main_id IS NULL
		ON CONFLICT(main_id) DO NOTHING`, data, t.Main)
	return changed(res, err, "delegation already enabled or Track predates team support")
}

func (r *Registry) Team(main string) (*protocol.Team, error) {
	var data []byte
	err := r.db.QueryRow(`SELECT ledger FROM teams WHERE main_id=?`, main).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var t protocol.Team
	if err := json.Unmarshal(data, &t); err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *Registry) SaveTeam(t *protocol.Team, decisions int) error {
	data, err := json.Marshal(t)
	if err != nil {
		return err
	}
	res, err := r.db.Exec(`UPDATE teams SET ledger=?,decisions=? WHERE main_id=?`, data, decisions, t.Main)
	return changed(res, err, "team no longer available")
}

func (r *Registry) DecisionCounts() (map[string]int, error) {
	rows, err := r.db.Query(`SELECT main_id, decisions FROM teams WHERE decisions > 0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var id string
		var count int
		if err := rows.Scan(&id, &count); err != nil {
			return nil, err
		}
		counts[id] = count
	}
	return counts, rows.Err()
}
