-- Per-plugin settings values, as a JSON object keyed by setting name.
ALTER TABLE plugins ADD COLUMN settings TEXT NOT NULL DEFAULT '{}';
