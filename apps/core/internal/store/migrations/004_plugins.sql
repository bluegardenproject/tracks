CREATE TABLE IF NOT EXISTS plugins (
    name TEXT PRIMARY KEY NOT NULL,
    version TEXT NOT NULL,
    digest TEXT NOT NULL,
    manifest BLOB NOT NULL
);

CREATE TABLE IF NOT EXISTS station_plugins (
    station_id TEXT NOT NULL REFERENCES stations(id) ON DELETE CASCADE,
    name TEXT NOT NULL REFERENCES plugins(name),
    PRIMARY KEY(station_id, name)
);
