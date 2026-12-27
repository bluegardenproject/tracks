CREATE TABLE IF NOT EXISTS teams (
    main_id TEXT PRIMARY KEY NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    ledger BLOB NOT NULL,
    decisions INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS participants (
    session_id TEXT PRIMARY KEY NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    key_hash BLOB NOT NULL UNIQUE,
    main_id TEXT REFERENCES teams(main_id) ON DELETE RESTRICT,
    assignment TEXT,
    UNIQUE(main_id, assignment),
    CHECK ((main_id IS NULL) = (assignment IS NULL))
);
