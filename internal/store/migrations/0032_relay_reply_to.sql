-- The question a message answers, by its ID on the same relay; 0 for
-- none. A question is open while no answer replies to it. Checked in
-- internal/relay and internal/tracks, as the envelope's other fields.
ALTER TABLE relay_messages ADD COLUMN reply_to INTEGER NOT NULL DEFAULT 0;
