CREATE TABLE IF NOT EXISTS workflow_evidence (
    run_id TEXT PRIMARY KEY NOT NULL REFERENCES workflow_runs(id) ON DELETE CASCADE,
    approval TEXT NOT NULL,
    findings BLOB NOT NULL
);

CREATE TRIGGER IF NOT EXISTS revoke_waiting_runs AFTER DELETE ON workflow_grants
BEGIN
    UPDATE workflow_runs SET state='cancelled'
    WHERE state='waiting' AND id IN
        (SELECT run_id FROM workflow_evidence WHERE approval=OLD.approval);
END;
