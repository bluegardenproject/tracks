-- The decision inbox (docs/design/trains.md, Phase 3 step 3): what a
-- track asks the user to decide, in the Relay Station. Options, refs and
-- the answer are checked in internal/decision.
CREATE TABLE decisions (
  id          INTEGER PRIMARY KEY,
  track_id    TEXT    NOT NULL REFERENCES tracks (id) ON DELETE CASCADE,
  asker       TEXT    NOT NULL, -- 'track' for the track's agent, 'tracks' for Tracks itself
  topic       TEXT    NOT NULL DEFAULT '', -- what part of Tracks asked, '' for an agent
  question    TEXT    NOT NULL,
  body        TEXT    NOT NULL DEFAULT '',
  refs        TEXT    NOT NULL DEFAULT '', -- the relay's refs, JSON; '' for none
  options     TEXT    NOT NULL DEFAULT '', -- the options' labels, JSON; '' for none
  state       TEXT    NOT NULL, -- open, answered, withdrawn, closed
  answer      TEXT    NOT NULL DEFAULT '', -- the option chosen, '' for none
  reply       TEXT    NOT NULL DEFAULT '', -- the user's words, '' for none
  message     INTEGER NOT NULL DEFAULT 0, -- the answer's relay message, 0 for none
  at          INTEGER NOT NULL, -- Unix milliseconds, UTC: opened
  reminded_at INTEGER NOT NULL DEFAULT 0, -- when its reminder went, 0 for not yet
  settled_at  INTEGER NOT NULL DEFAULT 0  -- answered, withdrawn or closed, 0 while open
) STRICT;

CREATE INDEX decisions_open ON decisions (track_id, state);
