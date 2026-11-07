-- A member's standing: why they were banned, and whether fleet control has
-- applied their status yet (holds and new credentials for a ban, the ban's
-- holds released for an unban).
ALTER TABLE members ADD COLUMN reason TEXT NOT NULL DEFAULT '';
ALTER TABLE members ADD COLUMN standing_applied INTEGER NOT NULL DEFAULT 1 CHECK (standing_applied IN (0, 1));
CREATE INDEX members_standing_to_apply ON members (standing_applied) WHERE standing_applied = 0;
