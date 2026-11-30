-- A repo's checks: commands an agent runs by name, through tracks check,
-- to know a change is good (docs/design/trains.md, Phase 3 step 5).
CREATE TABLE repo_checks (
  repo_id  INTEGER NOT NULL REFERENCES repos (id) ON DELETE CASCADE,
  position INTEGER NOT NULL, -- the order in the repo form, which tracks check runs them in
  name     TEXT    NOT NULL, -- lowercase letters, digits and dashes
  command  TEXT    NOT NULL, -- {args} stands for a run's arguments
  PRIMARY KEY (repo_id, position),
  UNIQUE (repo_id, name)
) STRICT;
