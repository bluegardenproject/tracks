-- The trains a track started from plugins (docs/design/trains.md): the
-- title it gave each and the plugin's display name at the time. A row
-- stays after its train ends, so a handle once given is not given again
-- on the track; it goes with the track.
CREATE TABLE trains (
  track_id     TEXT    NOT NULL REFERENCES tracks (id) ON DELETE CASCADE,
  handle       TEXT    NOT NULL,
  kind         TEXT    NOT NULL, -- '<plugin>/<train>'
  title        TEXT    NOT NULL DEFAULT '', -- '' for none
  display_name TEXT    NOT NULL DEFAULT '', -- the plugin's display name when it started
  at           INTEGER NOT NULL, -- Unix milliseconds, UTC
  PRIMARY KEY (track_id, handle)
) STRICT;
