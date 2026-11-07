-- An instance taken off its server leaves rather than going at once: out of
-- rotation and held, while relays still serve it, until its sessions finish.
ALTER TABLE assignments ADD COLUMN leaving_since    TEXT NOT NULL DEFAULT ''; -- by fleet control's clock; empty when not leaving
ALTER TABLE assignments ADD COLUMN leaving_revision INTEGER NOT NULL DEFAULT 0; -- the revision that took it out of rotation to leave
