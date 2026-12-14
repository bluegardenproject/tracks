-- A side track kept open after one of its pull requests settled
-- (docs/design/trains.md, "End on merge"): the PR is polled until no
-- comment waits on it, or its settling waits for the track to run again.
-- told says its main track heard of the PR settling. A hold goes with its
-- track.
CREATE TABLE side_holds (
  track_id TEXT    NOT NULL REFERENCES tracks (id) ON DELETE CASCADE,
  url      TEXT    NOT NULL,
  told     INTEGER NOT NULL DEFAULT 0 CHECK (told IN (0, 1)),
  PRIMARY KEY (track_id, url)
) STRICT;
