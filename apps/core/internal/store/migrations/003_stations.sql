CREATE TABLE IF NOT EXISTS stations (
    id TEXT PRIMARY KEY NOT NULL,
    name TEXT NOT NULL UNIQUE COLLATE NOCASE,
    engine TEXT NOT NULL DEFAULT '',
    model TEXT NOT NULL DEFAULT ''
);
INSERT INTO stations(id, name) VALUES ('default', 'Default') ON CONFLICT(id) DO NOTHING;

CREATE TABLE IF NOT EXISTS agent_defaults (
    singleton INTEGER PRIMARY KEY CHECK (singleton = 1),
    engine TEXT NOT NULL,
    model TEXT NOT NULL
);
INSERT INTO agent_defaults VALUES (1, 'claude', '') ON CONFLICT DO NOTHING;

CREATE TABLE IF NOT EXISTS repositories (
    path TEXT PRIMARY KEY NOT NULL
);
CREATE TABLE IF NOT EXISTS station_repositories (
    station_id TEXT NOT NULL REFERENCES stations(id) ON DELETE CASCADE,
    path TEXT NOT NULL REFERENCES repositories(path),
    PRIMARY KEY(station_id, path)
);

CREATE TABLE IF NOT EXISTS session_context (
    session_id TEXT PRIMARY KEY NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    station_id TEXT NOT NULL REFERENCES stations(id),
    model TEXT NOT NULL
);
INSERT OR IGNORE INTO session_context(session_id, station_id, model)
    SELECT id, 'default', '' FROM sessions;
