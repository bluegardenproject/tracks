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

func summary(run protocol.Run) ([]byte, error) {
	run.Report, run.State, run.Evidence, run.Results = "", "", nil, nil
	return json.Marshal(run)
}

func (r *Registry) CreateRun(run protocol.Run, grant string) error {
	data, err := summary(run)
	if err != nil {
		return err
	}
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`INSERT INTO workflow_runs(id,station_id,state,summary,report) VALUES (?,?,?,?,?)`,
		run.ID, run.StationID, run.State, data, run.Report); err != nil {
		return err
	}
	if _, err = tx.Exec(`INSERT INTO workflow_evidence(run_id,approval,findings) VALUES(?,?,?)`, run.ID, grant, []byte("{}")); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Registry) UpdateRun(run protocol.Run, from string) error {
	data, err := summary(run)
	if err != nil {
		return err
	}
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE workflow_runs SET state=?,summary=?,report=? WHERE id=? AND state=?`,
		run.State, data, run.Report, run.ID, from)
	if err := changed(res, err, "workflow run is no longer active"); err != nil {
		return err
	}
	if run.Evidence != nil {
		findings, err := json.Marshal(run.Evidence)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(`UPDATE workflow_evidence SET findings=? WHERE run_id=?`, findings, run.ID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Recovery and grant deletion can terminate a run without a live executor.
func restore(run *protocol.Run, state string) {
	run.State = state
	if state != "interrupted" && state != "cancelled" {
		return
	}
	for i := range run.Progress {
		s := &run.Progress[i]
		switch s.State {
		case "running", "pending", "waiting", "retrying":
			s.State = state
			if n := len(s.Attempts); n > 0 && (s.Attempts[n-1].State == "running" || s.Attempts[n-1].State == "waiting") {
				s.Attempts[n-1].State = state
			}
		}
	}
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
		restore(&run, state)
		runs = append(runs, run)
	}
	return runs, rows.Err()
}

func (r *Registry) Run(id string) (*protocol.Run, error) {
	var state, report string
	var data, findings []byte
	err := r.db.QueryRow(`SELECT state,summary,report,findings FROM workflow_runs
		LEFT JOIN workflow_evidence ON id=run_id WHERE id=?`, id).Scan(&state, &data, &report, &findings)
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
	restore(&run, state)
	run.Report = report
	if len(findings) > 0 {
		if err := json.Unmarshal(findings, &run.Evidence); err != nil {
			return nil, err
		}
	}
	if state == "completed" {
		run.Results = map[string]string{}
		for _, s := range run.Progress {
			for _, key := range s.Outputs {
				if s.State == "approved" {
					run.Results[key] = "true"
				} else {
					run.Results[key] = run.Evidence[s.ID]
				}
			}
		}
	}
	return &run, nil
}

func (r *Registry) ForgetRun(id string) error {
	res, err := r.db.Exec(`DELETE FROM workflow_runs WHERE id=? AND state NOT IN ('running','waiting')`, id)
	return changed(res, err, "only a finished run can be removed")
}
