CREATE TABLE IF NOT EXISTS workflow_grants (
    station_id TEXT NOT NULL,
    name TEXT NOT NULL,
    workflow TEXT NOT NULL,
    approval TEXT NOT NULL UNIQUE,
    action BLOB NOT NULL,
    credential_ref TEXT NOT NULL,
    PRIMARY KEY(station_id, workflow),
    FOREIGN KEY(station_id, name) REFERENCES station_plugins(station_id, name) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS workflow_runs (
    id TEXT PRIMARY KEY NOT NULL,
    station_id TEXT NOT NULL REFERENCES stations(id),
    state TEXT NOT NULL,
    summary BLOB NOT NULL,
    report TEXT NOT NULL
);
