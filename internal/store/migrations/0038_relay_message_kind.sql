-- The relay's kind 'message': the track's follow-up to a train or side track. SQLite can't change a
-- CHECK, so the table is rebuilt with the new kind in it.
CREATE TABLE relay_messages_new (
  id        INTEGER PRIMARY KEY,
  track_id  TEXT    NOT NULL REFERENCES tracks (id) ON DELETE CASCADE,
  sender    TEXT    NOT NULL, -- a handle: 'track', a train's, or 'tracks' for a notice
  recipient TEXT    NOT NULL, -- a handle; '' for a notice to all
  kind      TEXT    NOT NULL CHECK (kind IN ('report', 'event', 'question', 'answer', 'notice', 'message')),
  body      TEXT    NOT NULL,
  at        INTEGER NOT NULL, -- Unix milliseconds, UTC
  outcome   TEXT    NOT NULL DEFAULT '',
  refs      TEXT    NOT NULL DEFAULT '',
  reply_to  INTEGER NOT NULL DEFAULT 0
) STRICT;
INSERT INTO relay_messages_new (id, track_id, sender, recipient, kind, body, at, outcome, refs, reply_to)
  SELECT id, track_id, sender, recipient, kind, body, at, outcome, refs, reply_to FROM relay_messages;
DROP TABLE relay_messages;
ALTER TABLE relay_messages_new RENAME TO relay_messages;
CREATE INDEX relay_messages_track ON relay_messages (track_id, id);
