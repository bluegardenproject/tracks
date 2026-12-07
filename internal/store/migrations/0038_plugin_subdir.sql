-- The plugin's folder in its repository, '' for the repository's root.
ALTER TABLE plugins ADD COLUMN subdir TEXT NOT NULL DEFAULT '';
