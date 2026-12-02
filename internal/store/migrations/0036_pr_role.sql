-- A PR's role on a track: own (opened by the track) or attached (watched).
ALTER TABLE track_prs ADD COLUMN role TEXT NOT NULL DEFAULT 'own' CHECK (role IN ('own', 'attached'));
