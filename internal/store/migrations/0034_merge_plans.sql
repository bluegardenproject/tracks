-- Merge plans (docs/design/trains.md, Phase 3 step 4): an ordered list of
-- PRs a main track proposes for Tracks to merge, each pinned to its
-- approved commit SHA.
CREATE TABLE merge_plans (
  id          INTEGER PRIMARY KEY,
  track_id    TEXT    NOT NULL REFERENCES tracks (id) ON DELETE CASCADE,
  state       TEXT    NOT NULL, -- pending, approved, paused, stopped, done, cancelled
  decision_id INTEGER NOT NULL DEFAULT 0, -- current open decision, 0 for none
  created_at  INTEGER NOT NULL, -- Unix milliseconds, UTC
  updated_at  INTEGER NOT NULL  -- Unix milliseconds, UTC
) STRICT;

CREATE TABLE merge_plan_items (
  plan_id     INTEGER NOT NULL REFERENCES merge_plans (id) ON DELETE CASCADE,
  position    INTEGER NOT NULL,
  url         TEXT    NOT NULL,
  repo        TEXT    NOT NULL,
  number      INTEGER NOT NULL,
  head_branch TEXT    NOT NULL DEFAULT '',
  sha         TEXT    NOT NULL DEFAULT '',
  pending_sha TEXT    NOT NULL DEFAULT '',
  state       TEXT    NOT NULL, -- waiting, merging, merged, paused, stopped
  reason      TEXT    NOT NULL DEFAULT '',
  PRIMARY KEY (plan_id, position)
) STRICT;

CREATE INDEX merge_plans_track ON merge_plans (track_id, state);
CREATE INDEX merge_plans_decision ON merge_plans (decision_id) WHERE decision_id != 0;
