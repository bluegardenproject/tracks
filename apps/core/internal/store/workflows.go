package store

import (
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

func actionSettings(tx *sql.Tx, stations map[string]*protocol.Station) error {
	rows, err := tx.Query(`SELECT station_id, action FROM workflow_grants ORDER BY workflow`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var station string
		var data []byte
		if err := rows.Scan(&station, &data); err != nil {
			return err
		}
		var a protocol.WorkflowAction
		if err := json.Unmarshal(data, &a); err != nil {
			return err
		}
		st := stations[station]
		st.Actions = append(st.Actions, a)
	}
	return rows.Err()
}

func (r *Registry) Grant(station, name string, a protocol.WorkflowAction, ref string) error {
	data, err := json.Marshal(a)
	if err != nil {
		return err
	}
	res, err := r.db.Exec(`INSERT INTO workflow_grants(station_id,name,workflow,approval,action,credential_ref)
		VALUES (?,?,?,?,?,?) ON CONFLICT(station_id,workflow) DO NOTHING`, station, name, a.ID, a.Grant, data, ref)
	return changed(res, err, "already approved; revoke first to change access")
}

func (r *Registry) Revoke(station, workflow, approval string) error {
	res, err := r.db.Exec(`DELETE FROM workflow_grants WHERE station_id=? AND workflow=? AND approval=?`, station, workflow, approval)
	return changed(res, err, "workflow approval changed")
}

func (r *Registry) CredentialRef(station, workflow, approval string) (string, error) {
	var ref string
	err := r.db.QueryRow(`SELECT credential_ref FROM workflow_grants WHERE station_id=? AND workflow=? AND approval=?`,
		station, workflow, approval).Scan(&ref)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errors.New("approve this workflow in Station Settings first")
	}
	return ref, err
}

func (r *Registry) InterruptRuns() error {
	_, err := r.db.Exec(`UPDATE workflow_runs SET state='interrupted' WHERE state='running'`)
	return err
}

func (r *Registry) SaveRun(run protocol.Run, create bool) error {
	report, state := run.Report, run.State
	run.Report, run.State = "", ""
	data, err := json.Marshal(run)
	if err != nil {
		return err
	}
	if create {
		_, err = r.db.Exec(`INSERT INTO workflow_runs(id,station_id,state,summary,report) VALUES (?,?,?,?,?)`,
			run.ID, run.StationID, state, data, report)
		return err
	}
	res, err := r.db.Exec(`UPDATE workflow_runs SET state=?,summary=?,report=? WHERE id=? AND state='running'`,
		state, data, report, run.ID)
	return changed(res, err, "workflow run is no longer active")
}

func (r *Registry) Runs() ([]protocol.Run, error) {
	rows, err := r.db.Query(`SELECT state,summary FROM workflow_runs ORDER BY rowid DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var runs []protocol.Run
	for rows.Next() {
		var state string
		var data []byte
		if err := rows.Scan(&state, &data); err != nil {
			return nil, err
		}
		var run protocol.Run
		if err := json.Unmarshal(data, &run); err != nil {
			return nil, err
		}
		run.State = state
		runs = append(runs, run)
	}
	return runs, rows.Err()
}

func (r *Registry) Run(id string) (*protocol.Run, error) {
	var state, report string
	var data []byte
	err := r.db.QueryRow(`SELECT state,summary,report FROM workflow_runs WHERE id=?`, id).Scan(&state, &data, &report)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("workflow run no longer available")
	}
	if err != nil {
		return nil, err
	}
	var run protocol.Run
	if err := json.Unmarshal(data, &run); err != nil {
		return nil, err
	}
	run.State, run.Report = state, report
	return &run, nil
}

func (r *Registry) ForgetRun(id string) error {
	res, err := r.db.Exec(`DELETE FROM workflow_runs WHERE id=? AND state<>'running'`, id)
	return changed(res, err, "only a finished run can be removed")
}
