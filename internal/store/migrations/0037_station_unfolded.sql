-- The main tracks whose side tracks Station shows unfolded. A main track
-- without a row has its side tracks folded, the default.
CREATE TABLE station_unfolded (
  track_id TEXT PRIMARY KEY REFERENCES tracks (id) ON DELETE CASCADE
) STRICT;
